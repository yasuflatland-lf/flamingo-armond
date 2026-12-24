package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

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
	FindByIDsTx(ctx context.Context, tx repository.Tx, ids []domain.RoleID) (map[domain.RoleID]*domain.Role, error)
}

type adminUserRoleRepository interface {
	SetUserRolesTx(ctx context.Context, tx repository.Tx, userID string, roleIDs []domain.RoleID) error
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
	targetID, ok := domain.ParseID[domain.UserID](id)
	if !ok {
		return nil, nil
	}
	user, err := u.users.FindByID(ctx, string(targetID))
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

	targetID, ok := domain.ParseID[domain.UserID](id)
	if !ok {
		return AdminEditUserOutcome{Validation: NewInputValidationInfo("id", "user not found")}, nil
	}

	var blocked *AdminEditUserOutcome
	err = runInTx(ctx, u.tx, func(tx repository.Tx) error {
		var checkErr error
		blocked, checkErr = u.checkRoleChangeTx(ctx, tx, callerID, targetID, roleIDs)
		if checkErr != nil || blocked != nil {
			return checkErr
		}
		return u.applyUserEditTx(ctx, tx, targetID, patch, input.ExpectedVersion, roleIDs)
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

	user, err := refetchUser(ctx, u.users, string(targetID), "usecase: admin user edit: refetch")
	if err != nil {
		return AdminEditUserOutcome{}, err
	}
	return AdminEditUserOutcome{User: user}, nil
}

func (u *adminUserUsecase) checkRoleChangeTx(ctx context.Context, tx repository.Tx, callerID string, targetID domain.UserID, roleIDs []domain.RoleID) (blocked *AdminEditUserOutcome, err error) {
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

	switch domain.EvaluateRoleChange(domain.UserID(callerID) == targetID, len(roleIDs), resolved) {
	case domain.RoleChangeUnknownRole:
		return &AdminEditUserOutcome{Validation: NewInputValidationInfo("roleIds", "role not found")}, nil
	case domain.RoleChangeRevokesOwnAdmin:
		return &AdminEditUserOutcome{CannotRevokeOwnAdmin: true}, nil
	case domain.RoleChangeNeedsLastAdminGuard:
		return nil, guardAdminRemovalTx(
			ctx,
			tx,
			u.userRoles,
			string(targetID),
			"usecase: admin user edit",
			"cannot remove the admin role from the last admin account",
		)
	}
	return nil, nil
}

func (u *adminUserUsecase) applyUserEditTx(ctx context.Context, tx repository.Tx, targetID domain.UserID, patch repository.UserUpdate, expectedVersion int64, roleIDs []domain.RoleID) error {
	if err := u.users.UpdateTxVersioned(ctx, tx, string(targetID), patch, expectedVersion); err != nil {
		return wrapInfraErr(err, "usecase: admin user edit: update profile")
	}
	if err := u.userRoles.SetUserRolesTx(ctx, tx, string(targetID), roleIDs); err != nil {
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
	targetID, ok := domain.ParseID[domain.UserID](id)
	if !ok {
		return ucerr.NewValidationError("id", "user not found")
	}
	if domain.UserID(callerID) == targetID {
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
			string(targetID),
			"usecase: admin user: delete",
			"cannot delete the last admin account",
		); gerr != nil {
			if errors.Is(gerr, repository.ErrNotFound) {
				return ucerr.NewValidationError("id", "user not found")
			}
			return gerr
		}

		if derr := u.users.DeleteAuthUserTx(ctx, tx, string(targetID)); derr != nil {
			if errors.Is(derr, repository.ErrNotFound) {
				return ucerr.NewValidationError("id", "user not found")
			}
			return wrapInfraErr(derr, "usecase: admin user: delete")
		}
		return nil
	})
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

func normalizeAdminEditRoleIDs(roleIDs []string) ([]domain.RoleID, *InputValidationInfo) {
	if len(roleIDs) > maxAdminEditRoleIDs {
		return nil, NewInputValidationInfo("roleIds", fmt.Sprintf("at most %d ids per call", maxAdminEditRoleIDs))
	}
	out := make([]domain.RoleID, 0, len(roleIDs))
	seen := make(map[domain.RoleID]bool, len(roleIDs))
	for _, roleID := range roleIDs {
		if roleID == "" {
			return nil, NewInputValidationInfo("roleIds", "role ID is required")
		}
		key, ok := domain.ParseID[domain.RoleID](roleID)
		if !ok {
			return nil, NewInputValidationInfo("roleIds", "role not found")
		}
		if seen[key] {
			return nil, NewInputValidationInfo("roleIds", "role IDs must be unique")
		}
		seen[key] = true
		out = append(out, key)
	}
	return out, nil
}
