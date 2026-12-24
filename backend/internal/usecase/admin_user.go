package usecase

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type AdminEditUserInput struct {
	DisplayName     *string
	Bio             *string
	RoleIDs         []string
	ExpectedVersion int64
}

type AdminEditUserOutcome struct {
	User                 *domain.User
	Validation           *InputValidationInfo
	CannotRevokeOwnAdmin bool
	ConcurrentUpdate     bool
}

type AdminUserUsecase interface {
	List(
		ctx context.Context,
		first *int,
		after *PageCursor, search *string,
	) (*Connection[*domain.User], error)
	Get(ctx context.Context, id string) (*domain.User, error)
	EditUser(ctx context.Context, id string, input AdminEditUserInput) (AdminEditUserOutcome, error)
	DeleteUser(ctx context.Context, id string) error
}

// A narrow interface keeps test scaffolding small.
type adminUserRepository interface {
	FindByID(ctx context.Context, id string) (*domain.User, error)
	UpdateTxVersioned(ctx context.Context, tx repository.Tx, id string, patch repository.UserUpdate, expectedVersion int64) error
	FindCursor(ctx context.Context, id string) (*repository.UserCursor, error)
	ListPage(
		ctx context.Context,
		after *repository.UserCursor,
		first int,
		search *string,
	) ([]*domain.User, error)
	CountMatching(ctx context.Context, search *string) (int64, error)
	DeleteAuthUserTx(ctx context.Context, tx repository.Tx, id string) error
}

// FOR UPDATE prevents role renames or deletions between the guard check and the role write.
type adminRoleRepository interface {
	FindByIDsTx(ctx context.Context, tx repository.Tx, ids []string) (map[string]*domain.Role, error)
}

type adminUserRoleRepository interface {
	SetUserRolesTx(ctx context.Context, tx repository.Tx, userID string, roleIDs []string) error
	// Without the admin lock, a concurrent promotion could invalidate the membership check.
	HasRoleTx(ctx context.Context, tx repository.Tx, userID string, roleName domain.RoleName) (bool, error)
	AcquireAdminRoleLockTx(ctx context.Context, tx repository.Tx) error
	CountAdminsTx(ctx context.Context, tx repository.Tx) (int64, error)
}

type adminUserUsecase struct {
	users     adminUserRepository
	roles     adminRoleRepository
	userRoles adminUserRoleRepository
	tx        repository.TxRunner
	adminGate *AdminGate
}

func NewAdminUser(
	tx repository.TxRunner,
	users adminUserRepository,
	roles adminRoleRepository,
	userRoles adminUserRoleRepository,
	adminGate *AdminGate,
) AdminUserUsecase {
	if adminGate == nil {
		panic("usecase: admin user: adminGate is required")
	}
	return &adminUserUsecase{tx: tx, users: users, roles: roles, userRoles: userRoles, adminGate: adminGate}
}

func (u *adminUserUsecase) List(
	ctx context.Context,
	first *int,
	after *PageCursor, search *string,
) (*Connection[*domain.User], error) {
	if _, err := u.adminGate.Require(ctx, "usecase: admin user: check admin"); err != nil {
		return nil, err
	}

	wantFirst, err := resolveRelayPage(first, after, resolveAdminPageSize)
	if err != nil {
		return nil, err
	}

	afterCur, afterPresent, err := requirePageCursor(after, "after")
	if err != nil {
		return nil, err
	}
	// Ordering by immutable created_at means this connection never issues cursors with ordering metadata.
	if err := rejectOrderedCursor(afterCur, "after"); err != nil {
		return nil, err
	}
	var cursor *repository.UserCursor
	if afterPresent {
		cursor, err = u.users.FindCursor(ctx, afterCur.ID)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ucerr.NewValidationError("after", "cursor not found")
		}
		if err != nil {
			return nil, wrapInfraErr(err, "usecase: admin user: list: hydrate cursor")
		}
	}

	return buildConnection(wantFirst, afterPresent, connectionSpec[*domain.User]{
		id: func(u *domain.User) string { return string(u.ID) },
	}, func(repoFirst int) ([]*domain.User, error) {
		rows, err := u.users.ListPage(ctx, cursor, repoFirst, search)
		if err != nil {
			return nil, wrapInfraErr(err, "usecase: admin user: list")
		}
		return rows, nil
	}, func(ctx context.Context) (int64, error) {
		total, err := u.users.CountMatching(ctx, search)
		if err != nil {
			return 0, wrapInfraErr(err, "usecase: admin user: list: count")
		}
		return total, nil
	})
}

func (u *adminUserUsecase) Get(ctx context.Context, id string) (*domain.User, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: admin user: check admin"); err != nil {
		return nil, err
	}
	user, err := u.users.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil
		}
		return nil, wrapInfraErr(err, "usecase: admin user get")
	}
	return user, nil
}

// Refetch after commit so role loaders see the final state.
// The admin lock prevents concurrent role changes from leaving the system without an admin.
func (u *adminUserUsecase) EditUser(ctx context.Context, id string, input AdminEditUserInput) (AdminEditUserOutcome, error) {
	callerID, err := u.adminGate.Require(ctx, "usecase: admin user: check admin")
	if err != nil {
		return AdminEditUserOutcome{}, err
	}

	patch, info, err := buildUserProfilePatch(input.DisplayName, input.Bio)
	if err != nil {
		return AdminEditUserOutcome{}, err
	}
	if info != nil {
		return AdminEditUserOutcome{Validation: info}, nil
	}

	roleIDs, validation := normalizeAdminEditRoleIDs(input.RoleIDs)
	if validation != nil {
		return AdminEditUserOutcome{Validation: validation}, nil
	}

	var blocked *AdminEditUserOutcome
	err = runInTx(ctx, u.tx, func(tx repository.Tx) error {
		var checkErr error
		blocked, checkErr = u.checkRoleChangeTx(ctx, tx, callerID, id, roleIDs)
		if checkErr != nil || blocked != nil {
			return checkErr
		}
		return u.applyUserEditTx(ctx, tx, id, patch, input.ExpectedVersion, roleIDs)
	})

	if blocked != nil {
		return *blocked, nil
	}
	if err != nil {
		if isContextDone(err) {
			return AdminEditUserOutcome{}, err
		}
		if forbidden, ok := errors.AsType[*ucerr.ForbiddenError](err); ok {
			return AdminEditUserOutcome{}, forbidden
		}
		if errors.Is(err, repository.ErrConcurrentUpdate) {
			return AdminEditUserOutcome{ConcurrentUpdate: true}, nil
		}
		info, perr := mapAdminEditMutationError(err)
		if perr != nil {
			return AdminEditUserOutcome{}, perr
		}
		return AdminEditUserOutcome{Validation: info}, nil
	}

	user, err := refetchUser(ctx, u.users, id, "usecase: admin user edit: refetch")
	if err != nil {
		return AdminEditUserOutcome{}, err
	}
	return AdminEditUserOutcome{User: user}, nil
}

func (u *adminUserUsecase) checkRoleChangeTx(ctx context.Context, tx repository.Tx, callerID, targetID string, roleIDs []string) (blocked *AdminEditUserOutcome, err error) {
	if err := requireAdminCallerTx(ctx, tx, u.userRoles, callerID, "usecase: admin user edit"); err != nil {
		return nil, err
	}
	var resolved domain.RoleSet
	if len(roleIDs) > 0 {
		roles, err := u.roles.FindByIDsTx(ctx, tx, roleIDs)
		if err != nil {
			return nil, wrapInfraErr(err, "usecase: admin user edit: lookup roles")
		}
		resolved = domain.NewRoleSet(slices.Collect(maps.Values(roles))...)
	}

	switch domain.EvaluateRoleChange(sameUserID(callerID, targetID), len(roleIDs), resolved) {
	case domain.RoleChangeUnknownRole:
		return &AdminEditUserOutcome{Validation: NewInputValidationInfo("roleIds", "role not found")}, nil
	case domain.RoleChangeRevokesOwnAdmin:
		return &AdminEditUserOutcome{CannotRevokeOwnAdmin: true}, nil
	case domain.RoleChangeNeedsLastAdminGuard:
		return nil, guardAdminRemovalTx(
			ctx,
			tx,
			u.userRoles,
			targetID,
			"usecase: admin user edit",
			"cannot remove the admin role from the last admin account",
		)
	}
	return nil, nil
}

func (u *adminUserUsecase) applyUserEditTx(ctx context.Context, tx repository.Tx, targetID string, patch repository.UserUpdate, expectedVersion int64, roleIDs []string) error {
	if err := u.users.UpdateTxVersioned(ctx, tx, targetID, patch, expectedVersion); err != nil {
		return wrapInfraErr(err, "usecase: admin user edit: update profile")
	}
	if err := u.userRoles.SetUserRolesTx(ctx, tx, targetID, roleIDs); err != nil {
		return wrapInfraErr(err, "usecase: admin user edit: replace roles")
	}
	return nil
}

// ON DELETE CASCADE makes separate child deletions unnecessary.
// Blocking self-deletion prevents accidental lockout.
// The admin lock prevents promotions or removals between the membership check and deletion.
func (u *adminUserUsecase) DeleteUser(ctx context.Context, id string) error {
	callerID, err := u.adminGate.Require(ctx, "usecase: admin user: check admin")
	if err != nil {
		return err
	}
	if sameUserID(callerID, id) {
		return ucerr.NewForbiddenError("cannot delete your own account from the admin panel; use deleteMyAccount")
	}

	return runInTx(ctx, u.tx, func(tx repository.Tx) error {
		if err := requireAdminCallerTx(ctx, tx, u.userRoles, callerID, "usecase: admin user: delete"); err != nil {
			return err
		}
		if gerr := guardAdminRemovalTx(
			ctx,
			tx,
			u.userRoles,
			id,
			"usecase: admin user: delete",
			"cannot delete the last admin account",
		); gerr != nil {
			if errors.Is(gerr, repository.ErrNotFound) {
				return ucerr.NewValidationError("id", "user not found")
			}
			return gerr
		}

		if derr := u.users.DeleteAuthUserTx(ctx, tx, id); derr != nil {
			if errors.Is(derr, repository.ErrNotFound) {
				return ucerr.NewValidationError("id", "user not found")
			}
			return wrapInfraErr(derr, "usecase: admin user: delete")
		}
		return nil
	})
}

// Postgres compares UUID values even when their spellings differ.
func sameUserID(a, b string) bool {
	return canonicalUUIDKey(a) == canonicalUUIDKey(b)
}

func canonicalUUIDKey(s string) string {
	// uuid.Parse rejects some Postgres spellings, including braced UUIDs without hyphens.
	if u, ok := parsePgUUID(s); ok {
		return u.String()
	}
	// Without the fallback, urn:uuid: aliases could evade duplicate detection.
	// uuid.Parse skips brace checks for 38-character inputs.
	if u, err := uuid.Parse(s); err == nil && uuid.Validate(s) == nil {
		return u.String()
	}
	return s
}

// Postgres uuid_in allows matching braces and optional hyphens between four-digit groups.
func parsePgUUID(s string) (uuid.UUID, bool) {
	src, braced := strings.CutPrefix(s, "{")
	if braced {
		var closed bool
		if src, closed = strings.CutSuffix(src, "}"); !closed {
			return uuid.UUID{}, false
		}
	}
	var u uuid.UUID
	for i := range u {
		if len(src) < 2 {
			return uuid.UUID{}, false
		}
		if _, err := hex.Decode(u[i:i+1], []byte(src[:2])); err != nil {
			return uuid.UUID{}, false
		}
		src = src[2:]
		if len(src) > 0 && src[0] == '-' && i%2 == 1 && i < len(u)-1 {
			src = src[1:]
		}
	}
	return u, src == ""
}

func mapAdminEditMutationError(err error) (*InputValidationInfo, error) {
	return classifyRepoErr(err, "usecase: admin user edit: tx", []SentinelMapping{
		{repository.ErrUserNotFound, "id", "user not found"},
		{repository.ErrRoleNotFound, "roleIds", "role not found"},
		{repository.ErrNotFound, "id", "user or role not found"},
	})
}

// Unbounded role lists would inflate maps and the IN clause inside a FOR UPDATE transaction.
const maxAdminEditRoleIDs = 100

func normalizeAdminEditRoleIDs(roleIDs []string) ([]string, *InputValidationInfo) {
	if len(roleIDs) > maxAdminEditRoleIDs {
		return nil, NewInputValidationInfo("roleIds", fmt.Sprintf("at most %d ids per call", maxAdminEditRoleIDs))
	}
	out := make([]string, 0, len(roleIDs))
	seen := make(map[string]bool, len(roleIDs))
	for _, roleID := range roleIDs {
		if roleID == "" {
			return nil, NewInputValidationInfo("roleIds", "role ID is required")
		}
		key := canonicalUUIDKey(roleID)
		if seen[key] {
			return nil, NewInputValidationInfo("roleIds", "role IDs must be unique")
		}
		seen[key] = true
		out = append(out, key)
	}
	return out, nil
}
