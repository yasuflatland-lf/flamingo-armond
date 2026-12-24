package usecase

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type adminEditRow struct {
	user  domain.User
	roles map[string]bool
}

// A shallow snapshot suffices because writes replace rows and role sets.
type adminEditDB struct {
	adminUserRepository
	rows                map[string]adminEditRow
	roles               map[string]*domain.Role
	count               int64
	writes              []string
	failures            map[string]error
	tx                  repository.Tx
	locks, transactions int
}

func newAdminEditDB(otherAdmin bool, count int64) *adminEditDB {
	otherRole := "general"
	if otherAdmin {
		otherRole = "admin"
	}
	return &adminEditDB{
		rows: map[string]adminEditRow{
			"self":  {domain.User{ID: "self", Version: 7}, map[string]bool{"admin": true}},
			"other": {domain.User{ID: "other", Version: 7}, map[string]bool{otherRole: true}},
		},
		roles: map[string]*domain.Role{
			"admin":   {ID: "admin", Name: domain.AdminRoleName},
			"general": {ID: "general", Name: domain.GeneralRoleName},
		},
		count: count, failures: make(map[string]error),
	}
}

func (db *adminEditDB) usecase() AdminUserUsecase {
	return db.usecaseFor("self")
}

func (db *adminEditDB) usecaseFor(caller string) AdminUserUsecase {
	gate := NewAdminGate(&adminAuthChecker{admins: map[string]bool{caller: true}}, db)
	uc := NewAdminUser(nil, db, db, db, gate).(*adminUserUsecase)
	uc.tx = func(_ context.Context, fn func(repository.Tx) error) error {
		db.transactions++
		before := maps.Clone(db.rows)
		db.tx = &fakeTx{}
		db.locks = 0
		err := fn(db.tx)
		db.tx = nil
		if err != nil {
			db.rows = before
		}
		return err
	}
	return uc
}

func (db *adminEditDB) AcquireAdminRoleLockTx(_ context.Context, tx repository.Tx) error {
	if tx == nil || tx != db.tx {
		panic("lock outside transaction")
	}
	db.locks++
	return db.failures[fmt.Sprintf("lock%d", db.locks)]
}

func (db *adminEditDB) requireLockedTx(tx repository.Tx) {
	if tx == nil || tx != db.tx || db.locks == 0 {
		panic("operation outside locked transaction")
	}
}

func (db *adminEditDB) HasRoleTx(_ context.Context, tx repository.Tx, id string, name domain.RoleName) (bool, error) {
	db.requireLockedTx(tx)
	if err := db.failures["membership/"+id]; err != nil {
		return false, err
	}
	return db.rows[id].roles[string(name)], nil
}

func (db *adminEditDB) CountAdminsTx(_ context.Context, tx repository.Tx) (int64, error) {
	db.requireLockedTx(tx)
	if err := db.failures["count"]; err != nil {
		return 0, err
	}
	return db.count, nil
}

func (db *adminEditDB) FindByIDsTx(_ context.Context, tx repository.Tx, ids []string) (map[string]*domain.Role, error) {
	db.requireLockedTx(tx)
	if err := db.failures["lookup"]; err != nil && len(ids) > 0 {
		return nil, err
	}
	found := make(map[string]*domain.Role)
	for _, id := range ids {
		if role := db.roles[id]; role != nil {
			found[id] = role
		}
	}
	return found, nil
}

func (db *adminEditDB) UpdateTxVersioned(_ context.Context, tx repository.Tx, id string, patch repository.UserUpdate, version int64) error {
	db.requireLockedTx(tx)
	db.writes = append(db.writes, "update")
	if err := db.failures["update"]; err != nil {
		return err
	}
	row, ok := db.rows[id]
	if !ok {
		return repository.ErrNotFound
	}
	if row.user.Version != version {
		return repository.ErrConcurrentUpdate
	}
	if patch.DisplayName != nil {
		row.user.DisplayName = dnPtr(*patch.DisplayName)
	}
	if patch.Bio != nil {
		row.user.Bio = domain.BioFromPtr(patch.Bio)
	}
	row.user.Version++
	db.rows[id] = row
	return nil
}

func (db *adminEditDB) SetUserRolesTx(_ context.Context, tx repository.Tx, id string, ids []string) error {
	db.requireLockedTx(tx)
	db.writes = append(db.writes, "replace")
	if err := db.failures["replace"]; err != nil {
		return err
	}
	row, ok := db.rows[id]
	if !ok {
		return repository.ErrUserNotFound
	}
	row.roles = make(map[string]bool)
	for _, role := range ids {
		if db.roles[role] == nil {
			return repository.ErrRoleNotFound
		}
		row.roles[role] = true
	}
	db.rows[id] = row
	return nil
}

func (db *adminEditDB) FindByID(_ context.Context, id string) (*domain.User, error) {
	if db.tx != nil {
		panic("refetch before commit")
	}
	if err := db.failures["refetch"]; err != nil {
		return nil, err
	}
	row, ok := db.rows[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return &row.user, nil
}

func (db *adminEditDB) DeleteAuthUserTx(_ context.Context, tx repository.Tx, id string) error {
	db.requireLockedTx(tx)
	db.writes = append(db.writes, "delete")
	if err := db.failures["delete"]; err != nil {
		return err
	}
	if _, ok := db.rows[id]; !ok {
		return repository.ErrNotFound
	}
	delete(db.rows, id)
	return nil
}

type adminTarget struct {
	id    string
	admin bool
	count int64
}

func drawAdminTarget(t *rapid.T) adminTarget {
	id := rapid.SampledFrom([]string{"self", "other", "missing"}).Draw(t, "target")
	admin := id == "self" || (id == "other" && rapid.Bool().Draw(t, "admin"))
	// Draw independently so another user can exercise the last-admin guard.
	return adminTarget{id, admin, rapid.Int64Range(1, 3).Draw(t, "count")}
}

func (a adminTarget) editModel(ids []string, stale bool) (result string, noWrite bool) {
	unknown := slices.Contains(ids, "unknown")
	dropsAdmin := !slices.Contains(ids, "admin")
	switch {
	case unknown:
		return "roleIds", true
	case a.id == "self" && dropsAdmin:
		return "own", true
	case a.id == "other" && dropsAdmin && a.admin && a.count <= 1:
		return "forbidden", true
	case a.id == "missing":
		return "id", false
	case stale:
		return "concurrent", false
	default:
		return "success", false
	}
}

func (db *adminEditDB) checkAdmins(t *rapid.T) {
	for _, row := range db.rows {
		if row.roles["admin"] {
			return
		}
	}
	t.Fatal("no admin remaining")
}

// Use rapid.T so failing properties still shrink.
func requireForbiddenMessage(t *rapid.T, err error, message string) {
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
	require.Equal(t, message, forbidden.Message)
}

func TestAdminUser_EditUser_Property_MatchesModel(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		target := drawAdminTarget(t)
		db := newAdminEditDB(target.admin, target.count)
		before := maps.Clone(db.rows)
		input := AdminEditUserInput{ExpectedVersion: 7}
		for _, id := range []string{"admin", "general", "unknown"} {
			if rapid.Bool().Draw(t, "submit "+id) {
				input.RoleIDs = append(input.RoleIDs, id)
			}
		}
		stale := rapid.Bool().Draw(t, "stale")
		if stale {
			input.ExpectedVersion--
		}
		if rapid.Bool().Draw(t, "profile") {
			input.DisplayName = ptr("  Bob  ")
			input.Bio = ptr("")
		}
		want, noWrite := target.editModel(input.RoleIDs, stale)
		got, err := db.usecase().EditUser(adminCallerCtx("self"), target.id, input)
		db.checkAdmins(t)
		if noWrite {
			require.Empty(t, db.writes)
		} else if target.id == "missing" {
			require.Equal(t, []string{"update"}, db.writes)
		}
		if want != "success" {
			require.Equal(t, before, db.rows)
		}
		if want == "forbidden" {
			requireForbiddenMessage(t, err, "cannot remove the admin role from the last admin account")
			require.Zero(t, got)
			return
		}
		require.NoError(t, err)
		var expected AdminEditUserOutcome
		switch want {
		case "own":
			expected.CannotRevokeOwnAdmin = true
		case "concurrent":
			expected.ConcurrentUpdate = true
		case "roleIds":
			expected.Validation = NewInputValidationInfo("roleIds", "role not found")
		case "id":
			expected.Validation = NewInputValidationInfo("id", "user or role not found")
		case "success":
			row := before[target.id]
			row.user.Version++
			if input.DisplayName != nil {
				row.user.DisplayName = dnPtr("Bob")
				row.user.Bio = domain.BioFromPtr(ptr(""))
			}
			row.roles = make(map[string]bool)
			for _, role := range input.RoleIDs {
				row.roles[role] = true
			}
			before[target.id] = row
			require.Equal(t, before, db.rows)
			require.Equal(t, []string{"update", "replace"}, db.writes)
			expected.User = &row.user
		}
		require.Equal(t, expected, got)
	})
}

const selfDeleteMessage = "cannot delete your own account from the admin panel; use deleteMyAccount"

func drawPgSpelling(t *rapid.T, id uuid.UUID) string {
	digits := hex.EncodeToString(id[:])
	var spelling strings.Builder
	for i := 0; i < len(digits); i += 4 {
		group := digits[i : i+4]
		if rapid.Bool().Draw(t, "uppercase") {
			group = strings.ToUpper(group)
		}
		spelling.WriteString(group)
		if i+4 < len(digits) && rapid.Bool().Draw(t, "hyphen") {
			spelling.WriteByte('-')
		}
	}
	if rapid.Bool().Draw(t, "braces") {
		return "{" + spelling.String() + "}"
	}
	return spelling.String()
}

func TestParsePgUUID_Property_AcceptsEverySpelling(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		id := uuid.UUID(rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(t, "id"))
		spelling := drawPgSpelling(t, id)

		got, ok := parsePgUUID(spelling)
		require.True(t, ok)
		require.Equal(t, id, got)
		require.True(t, sameUserID(id.String(), spelling))

		other := id
		bit := rapid.IntRange(0, 127).Draw(t, "bit")
		other[bit/8] ^= 1 << (bit % 8)
		require.False(t, sameUserID(other.String(), spelling))
	})
}

func TestAdminUser_SelfGuards_Property_AnySpellingOfOwnID(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		id := uuid.UUID(rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(t, "id"))
		self := id.String()
		spelling := drawPgSpelling(t, id)
		ctx := adminCallerCtx(self)

		users := &mockAdminUserRepository{users: map[string]*domain.User{self: {ID: domain.UserID(self)}}}
		auth := &adminAuthChecker{admins: map[string]bool{self: true}}
		roles := &mockAdminRoleRepository{
			roles: map[string]*domain.Role{
				"r-general": {ID: "r-general", Name: "general"},
			},
		}
		uc, _, _, userRoles := buildAdminUC(users, roles, nil, auth)
		outcome, err := uc.EditUser(ctx, spelling, AdminEditUserInput{RoleIDs: []string{"r-general"}})
		require.NoError(t, err)
		require.Equal(t, AdminEditUserOutcome{CannotRevokeOwnAdmin: true}, outcome)
		require.Zero(t, userRoles.setCalls)

		roles = &mockAdminRoleRepository{
			roles: map[string]*domain.Role{
				"r-admin": {ID: "r-admin", Name: domain.AdminRoleName},
			},
		}
		uc, _, _, userRoles = buildAdminUC(users, roles, nil, auth)
		outcome, err = uc.EditUser(ctx, spelling, AdminEditUserInput{RoleIDs: []string{"r-unknown"}})
		require.NoError(t, err)
		require.Equal(t, AdminEditUserOutcome{
			Validation: &InputValidationInfo{Field: "roleIds", Message: "role not found"},
		}, outcome)
		require.Zero(t, userRoles.setCalls)

		db := newAdminEditDB(false, 1)
		err = db.usecaseFor(self).DeleteUser(ctx, spelling)
		forbidden, ok := errors.AsType[*ucerr.ForbiddenError](err)
		require.True(t, ok)
		require.Equal(t, selfDeleteMessage, forbidden.Message)
		require.Zero(t, db.transactions)
		require.Empty(t, db.writes)
	})
}

func TestAdminUser_DeleteUser_Property_MatchesModel(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		target := drawAdminTarget(t)
		db := newAdminEditDB(target.admin, target.count)
		want := maps.Clone(db.rows)
		err := db.usecase().DeleteUser(adminCallerCtx("self"), target.id)
		db.checkAdmins(t)
		switch {
		case target.id == "self":
			requireForbiddenMessage(t, err, selfDeleteMessage)
			require.Empty(t, db.writes)
		case target.admin && target.count <= 1:
			requireForbiddenMessage(t, err, "cannot delete the last admin account")
			require.Empty(t, db.writes)
		case target.id == "missing":
			require.Equal(t, []string{"delete"}, db.writes)
			var validation *ucerr.ValidationError
			require.ErrorAs(t, err, &validation)
			require.Equal(t, "id", validation.Field)
			require.Equal(t, "user not found", validation.Message)
		default:
			require.NoError(t, err)
			delete(want, target.id)
			require.Equal(t, []string{"delete"}, db.writes)
		}
		require.Equal(t, want, db.rows)
	})
}

func TestAdminUser_EditUser_InputValidation(t *testing.T) {
	t.Parallel()
	ids := make([]string, maxAdminEditRoleIDs+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("role-%d", i)
	}
	for _, tc := range []struct {
		name  string
		input AdminEditUserInput
		field string
	}{
		{"long name", AdminEditUserInput{DisplayName: ptr(strings.Repeat("a", domain.DisplayNameMax+1))}, "displayName"},
		{"long bio", AdminEditUserInput{Bio: ptr(strings.Repeat("b", domain.BioMax+1))}, "bio"},
		{"duplicate", AdminEditUserInput{RoleIDs: []string{"general", "general"}}, "roleIds"},
		{"over cap", AdminEditUserInput{RoleIDs: ids}, "roleIds"},
		{"empty ID", AdminEditUserInput{RoleIDs: []string{""}}, "roleIds"},
		{"at cap", AdminEditUserInput{RoleIDs: ids[:maxAdminEditRoleIDs], ExpectedVersion: 7, DisplayName: ptr(strings.Repeat("a", domain.DisplayNameMax)), Bio: ptr(strings.Repeat("b", domain.BioMax))}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newAdminEditDB(false, 2)
			for _, id := range ids {
				db.roles[id] = &domain.Role{ID: id, Name: domain.GeneralRoleName}
			}
			got, err := db.usecase().EditUser(adminCallerCtx("self"), "other", tc.input)
			require.NoError(t, err)
			assertAdminEditUserOutcomeXOR(t, got)
			if tc.field == "" {
				require.NotNil(t, got.User)
				require.Len(t, db.rows["other"].roles, maxAdminEditRoleIDs)
				return
			}
			require.NotNil(t, got.Validation)
			require.Equal(t, tc.field, got.Validation.Field)
			require.Zero(t, db.transactions)
			require.Empty(t, db.writes)
		})
	}
}

type adminFailureStep struct{ call, stage string }

func adminGuardSteps(prefix string) []adminFailureStep {
	return []adminFailureStep{
		{"lock1", prefix + ": lock admin role"},
		{"membership/self", prefix + ": check caller admin role"},
		{"lock2", prefix + ": count admins"},
		{"membership/other", prefix + ": check admin role"},
		{"count", prefix + ": count admins"},
	}
}

func checkAdminFailures(t *testing.T, steps []adminFailureStep, run func(AdminUserUsecase) error) {
	t.Helper()
	for _, step := range steps {
		causes := []error{errors.New("database failure"), context.Canceled}
		if step.call == "refetch" {
			causes = append(causes, repository.ErrNotFound)
		}
		for _, cause := range causes {
			t.Run(step.call+"/"+cause.Error(), func(t *testing.T) {
				db := newAdminEditDB(true, 2)
				before := maps.Clone(db.rows)
				db.failures[step.call] = cause
				err := run(db.usecase())
				if cause == context.Canceled {
					require.True(t, err == context.Canceled, "got %v", err)
				} else {
					require.ErrorIs(t, err, cause)
					stage := step.stage
					if cause == repository.ErrNotFound {
						stage += ": user disappeared"
					}
					require.True(t, strings.HasSuffix(err.Error(), stage+": "+cause.Error()), "got %v, want stage %s", err, stage)
				}
				if step.call == "refetch" {
					require.Equal(t, int64(8), db.rows["other"].user.Version)
				} else {
					require.Equal(t, before, db.rows)
				}
			})
		}
	}
}

func TestAdminUser_EditUser_StepFailures(t *testing.T) {
	t.Parallel()
	const prefix = "usecase: admin user edit"
	steps := append(adminGuardSteps(prefix),
		adminFailureStep{"lookup", prefix + ": lookup roles"},
		adminFailureStep{"update", prefix + ": update profile"},
		adminFailureStep{"replace", prefix + ": replace roles"},
		adminFailureStep{"refetch", prefix + ": refetch"},
	)
	run := func(uc AdminUserUsecase) error {
		_, err := uc.EditUser(adminCallerCtx("self"), "other", AdminEditUserInput{ExpectedVersion: 7, RoleIDs: []string{"general"}})
		return err
	}
	checkAdminFailures(t, steps, run)
	t.Run("membership/other/not found", func(t *testing.T) {
		db := newAdminEditDB(true, 2)
		db.failures["membership/other"] = repository.ErrUserNotFound
		got, err := db.usecase().EditUser(adminCallerCtx("self"), "other", AdminEditUserInput{ExpectedVersion: 7})
		require.NoError(t, err)
		require.Equal(t, AdminEditUserOutcome{Validation: NewInputValidationInfo("id", "user not found")}, got)
		require.Empty(t, db.writes)
	})
}

func TestAdminUser_DeleteUser_StepFailures(t *testing.T) {
	t.Parallel()
	const prefix = "usecase: admin user: delete"
	steps := append(adminGuardSteps(prefix), adminFailureStep{"delete", prefix})
	checkAdminFailures(t, steps, func(uc AdminUserUsecase) error {
		return uc.DeleteUser(adminCallerCtx("self"), "other")
	})
	t.Run("membership/other/not found", func(t *testing.T) {
		db := newAdminEditDB(true, 2)
		db.failures["membership/other"] = repository.ErrUserNotFound
		err := db.usecase().DeleteUser(adminCallerCtx("self"), "other")
		assertValidationError(t, err, "id", "user not found")
		require.Empty(t, db.writes)
	})
}
