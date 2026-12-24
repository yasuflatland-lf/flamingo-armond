package usecase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type mockUserRepository struct {
	findResult    *domain.User
	findErr       error
	updateResult  *domain.User
	updateErr     error
	capturedPatch repository.UserUpdate

	deleteAuthErr    error
	deleteAuthCalls  int
	lastDeleteAuthID string

	authUserMissing bool
	authUserErr     error
	authExistsID    string
}

func (m *mockUserRepository) FindByID(_ context.Context, _ string) (*domain.User, error) {
	return m.findResult, m.findErr
}

func (m *mockUserRepository) Update(_ context.Context, _ string, patch repository.UserUpdate) (*domain.User, error) {
	m.capturedPatch = patch
	return m.updateResult, m.updateErr
}

func (m *mockUserRepository) DeleteAuthUserTx(_ context.Context, _ repository.Tx, id string) error {
	m.deleteAuthCalls++
	m.lastDeleteAuthID = id
	return m.deleteAuthErr
}

func (m *mockUserRepository) AuthUserExists(_ context.Context, id string) (bool, error) {
	m.authExistsID = id
	return !m.authUserMissing, m.authUserErr
}

type mockUserRolesRepository struct {
	adminCount         int64
	countAdminsErr     error
	lockErr            error
	lockCalls          int
	countCalls         int
	isAdmin            bool
	hasRoleErr         error
	hasRoleCalls       int
	lockCallsAtHasRole int
}

func (m *mockUserRolesRepository) AcquireAdminRoleLockTx(_ context.Context, _ repository.Tx) error {
	m.lockCalls++
	return m.lockErr
}

func (m *mockUserRolesRepository) HasRoleTx(_ context.Context, _ repository.Tx, _ string, _ domain.RoleName) (bool, error) {
	m.hasRoleCalls++
	m.lockCallsAtHasRole = m.lockCalls
	return m.isAdmin, m.hasRoleErr
}

func (m *mockUserRolesRepository) CountAdminsTx(_ context.Context, _ repository.Tx) (int64, error) {
	m.countCalls++
	return m.adminCount, m.countAdminsErr
}

func authedCtx(sub string) context.Context {
	return auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: sub})
}

func anonCtx() context.Context {
	return context.Background()
}

func ptr(s string) *string { return &s }

// Go disallows taking the address of a conversion such as domain.DisplayName(s).
func dnPtr(s string) *domain.DisplayName {
	d := domain.DisplayName(s)
	return &d
}

func TestUserUsecase_Me(t *testing.T) {
	t.Parallel()

	alice := dnPtr("Alice")
	cases := []struct {
		name            string
		ctx             context.Context
		findResult      *domain.User
		findErr         error
		authUserMissing bool
		authUserErr     error
		wantErr         string
		wantInternal    string
		wantID          string
	}{
		{
			name:    "unauthenticated returns UNAUTHENTICATED",
			ctx:     anonCtx(),
			wantErr: "UNAUTHENTICATED",
		},
		{
			name:       "normal returns user from repo",
			ctx:        authedCtx("u1"),
			findResult: &domain.User{ID: "u1", DisplayName: alice},
			wantID:     "u1",
		},
		{
			name:    "ErrNotFound with auth row present returns empty user with no error",
			ctx:     authedCtx("u1"),
			findErr: repository.ErrNotFound,
			wantID:  "u1",
		},
		{
			name:            "ErrNotFound with auth row gone returns UNAUTHENTICATED",
			ctx:             authedCtx("u1"),
			findErr:         repository.ErrNotFound,
			authUserMissing: true,
			wantErr:         "UNAUTHENTICATED",
		},
		{
			name:         "auth-row probe failure returns INTERNAL",
			ctx:          authedCtx("u1"),
			findErr:      repository.ErrNotFound,
			authUserErr:  errors.New("auth schema unreachable"),
			wantErr:      "INTERNAL",
			wantInternal: "usecase: user: me: auth user exists",
		},
		{
			name:    "non-ErrNotFound DB error returns INTERNAL",
			ctx:     authedCtx("u1"),
			findErr: errors.New("db died"),
			wantErr: "INTERNAL",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := &mockUserRepository{
				findResult:      tc.findResult,
				findErr:         tc.findErr,
				authUserMissing: tc.authUserMissing,
				authUserErr:     tc.authUserErr,
			}
			uc := NewUserUsecase(nil, repo, nil, newTestLogger())

			p, err := uc.Me(tc.ctx)

			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				switch tc.wantErr {
				case "UNAUTHENTICATED":
					assertUnauthenticated(t, err)
				case "INTERNAL":
					wantSubstr := tc.wantInternal
					if wantSubstr == "" {
						wantSubstr = "usecase: user: me: find user by ID"
					}
					assertInternalChain(t, err, wantSubstr)
				default:
					t.Fatalf("unhandled wantErr code %q in test", tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if p == nil {
				t.Fatal("expected user, got nil")
			}
			if string(p.ID) != tc.wantID {
				t.Fatalf("expected user.ID=%q, got %q", tc.wantID, p.ID)
			}
		})
	}
}

func TestUserUsecase_Me_ProvisioningRace_LogsWarn(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repo := &mockUserRepository{findErr: repository.ErrNotFound}
	uc := NewUserUsecase(nil, repo, nil, logger)

	p, err := uc.Me(authedCtx("u1"))
	if err != nil {
		t.Fatalf("Me: unexpected error: %v", err)
	}
	if p == nil || string(p.ID) != "u1" {
		t.Fatalf("Me: expected empty user with ID=u1, got %#v", p)
	}
	if repo.authExistsID != "u1" {
		t.Fatalf("AuthUserExists ID = %q, want u1", repo.authExistsID)
	}

	out := buf.String()
	if !strings.Contains(out, `"level":"WARN"`) {
		t.Fatalf("expected a WARN log line, got %q", out)
	}
	if !strings.Contains(out, "user row missing for authenticated user") {
		t.Fatalf("expected the degrade warn message, got %q", out)
	}
}

// A provisioning warning for a deleted account would mislead operators into investigating the trigger.
func TestUserUsecase_Me_DeletedAccount_NoWarn(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repo := &mockUserRepository{findErr: repository.ErrNotFound, authUserMissing: true}
	uc := NewUserUsecase(nil, repo, nil, logger)

	if _, err := uc.Me(authedCtx("u1")); !errors.Is(err, ucerr.ErrUnauthenticated) {
		t.Fatalf("Me: expected ucerr.ErrUnauthenticated, got %v", err)
	}
	if out := buf.String(); strings.Contains(out, "user row missing for authenticated user") {
		t.Fatalf("deleted account must not emit the provisioning-race warn, got %q", out)
	}
}

func TestUserUsecase_UpdateUser(t *testing.T) {
	t.Parallel()

	returned := &domain.User{ID: "u1", DisplayName: dnPtr("Alice")}

	// Each ZWJ family sequence counts as one grapheme cluster.
	familyEmoji := "👨‍👩‍👧‍👦"
	familyEmoji3 := "👨‍👩‍👧"

	cases := []struct {
		name          string
		ctx           context.Context
		input         UpdateUserInput
		repoResult    *domain.User
		repoErr       error
		wantErrCode   string
		wantErrField  string
		wantRepoName  *string
		wantRepoBio   *string
		checkBioIsNil bool
	}{
		{
			name:        "unauthenticated returns UNAUTHENTICATED",
			ctx:         anonCtx(),
			input:       UpdateUserInput{DisplayName: "Alice"},
			wantErrCode: "UNAUTHENTICATED",
		},
		{
			name:         "empty displayName returns BAD_USER_INPUT",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: ""},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "displayName",
		},
		{
			name:         "NUL in DisplayName returns BAD_USER_INPUT",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "a\x00b"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "displayName",
		},
		{
			name:       "50-rune displayName with emoji passes",
			ctx:        authedCtx("u1"),
			input:      UpdateUserInput{DisplayName: strings.Repeat("🦩", 50)},
			repoResult: returned,

			wantRepoName: ptr(strings.Repeat("🦩", 50)),
		},
		{
			name:          "bio==nil passes through as nil to repo",
			ctx:           authedCtx("u1"),
			input:         UpdateUserInput{DisplayName: "Alice", Bio: nil},
			repoResult:    returned,
			wantRepoName:  ptr("Alice"),
			checkBioIsNil: true,
		},
		{
			name:         "bio==&\"\" explicit clear passes through",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "Alice", Bio: ptr("")},
			repoResult:   returned,
			wantRepoName: ptr("Alice"),
			wantRepoBio:  ptr(""),
		},
		{
			name:         "bio==&\"hello\" passes through",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "Alice", Bio: ptr("hello")},
			repoResult:   returned,
			wantRepoName: ptr("Alice"),
			wantRepoBio:  ptr("hello"),
		},
		{
			name:         "displayName with surrounding whitespace is trimmed before repo",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "  Alice  "},
			repoResult:   returned,
			wantRepoName: ptr("Alice"),
		},
		{
			name:        "repo error wrapped as INTERNAL",
			ctx:         authedCtx("u1"),
			input:       UpdateUserInput{DisplayName: "Alice"},
			repoErr:     fmt.Errorf("db exploded"),
			wantErrCode: "INTERNAL",
		},
		{
			name:         "displayName_max_ok: 50 ASCII graphemes passes",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: strings.Repeat("a", 50)},
			repoResult:   returned,
			wantRepoName: ptr(strings.Repeat("a", 50)),
		},
		{
			name:         "displayName_over_max: 51 ASCII graphemes returns BAD_USER_INPUT",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: strings.Repeat("a", 51)},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "displayName",
		},
		{
			name:         "displayName_emoji_zwj_50: 50 ZWJ family graphemes passes",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: strings.Repeat(familyEmoji, 50)},
			repoResult:   returned,
			wantRepoName: ptr(strings.Repeat(familyEmoji, 50)),
		},
		{
			name:         "displayName_emoji_zwj_51: 51 ZWJ family graphemes returns BAD_USER_INPUT",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: strings.Repeat(familyEmoji, 51)},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "displayName",
		},
		{
			name:         "bio_max_500_ok: 500 ASCII graphemes bio passes",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "valid", Bio: ptr(strings.Repeat("b", 500))},
			repoResult:   returned,
			wantRepoName: ptr("valid"),
			wantRepoBio:  ptr(strings.Repeat("b", 500)),
		},
		{
			name:         "bio_over_500: 501 ASCII graphemes bio returns BAD_USER_INPUT",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "valid", Bio: ptr(strings.Repeat("b", 501))},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "bio",
		},
		{
			name:         "bio_emoji_zwj_500: 500 ZWJ family graphemes bio passes",
			ctx:          authedCtx("u1"),
			input:        UpdateUserInput{DisplayName: "valid", Bio: ptr(strings.Repeat(familyEmoji3, 500))},
			repoResult:   returned,
			wantRepoName: ptr("valid"),
			wantRepoBio:  ptr(strings.Repeat(familyEmoji3, 500)),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := &mockUserRepository{updateResult: tc.repoResult, updateErr: tc.repoErr}
			uc := NewUserUsecase(nil, repo, nil, newTestLogger())

			outcome, err := uc.UpdateUser(tc.ctx, tc.input)

			if tc.wantErrCode != "" {
				switch tc.wantErrCode {
				case "UNAUTHENTICATED":
					if err == nil {
						t.Fatal("expected error, got nil")
					}
					assertUnauthenticated(t, err)
				case "BAD_USER_INPUT":
					if err != nil {
						t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
					}
					if outcome.User != nil {
						t.Fatal("expected nil User on validation failure")
					}
					if repo.capturedPatch.DisplayName != nil {
						t.Fatal("repository.Update must not be called on validation failure")
					}
					if outcome.Validation == nil {
						t.Fatal("expected non-nil Validation on BAD_USER_INPUT case")
					}
					if tc.wantErrField != "" && outcome.Validation.Field != tc.wantErrField {
						t.Fatalf("expected Validation.Field=%q, got %q", tc.wantErrField, outcome.Validation.Field)
					}
				case "INTERNAL":
					if err == nil {
						t.Fatal("expected error, got nil")
					}
					assertInternalChain(t, err, "usecase: user: update: update user")
				default:
					t.Fatalf("unhandled wantErrCode %q in test", tc.wantErrCode)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if outcome.User == nil {
				t.Fatal("expected non-nil User on success")
			}
			if outcome.Validation != nil {
				t.Fatalf("expected nil Validation on success, got %+v", outcome.Validation)
			}

			if tc.wantRepoName != nil {
				if repo.capturedPatch.DisplayName == nil {
					t.Fatal("expected DisplayName in patch, got nil")
				}
				if *repo.capturedPatch.DisplayName != *tc.wantRepoName {
					t.Fatalf("expected repo displayName=%q, got %q", *tc.wantRepoName, *repo.capturedPatch.DisplayName)
				}
			}

			switch {
			case tc.checkBioIsNil:
				if repo.capturedPatch.Bio != nil {
					t.Fatalf("expected Bio==nil in patch, got %v", *repo.capturedPatch.Bio)
				}
			case tc.wantRepoBio != nil:
				if repo.capturedPatch.Bio == nil {
					t.Fatalf("expected Bio==%q in patch, got nil", *tc.wantRepoBio)
				}
				if *repo.capturedPatch.Bio != *tc.wantRepoBio {
					t.Fatalf("expected repo bio=%q, got %q", *tc.wantRepoBio, *repo.capturedPatch.Bio)
				}
			}
		})
	}
}

func TestUserUsecase_UpdateUser_PropagatesCancelled(t *testing.T) {
	t.Parallel()

	repo := &mockUserRepository{updateErr: context.Canceled}
	uc := NewUserUsecase(nil, repo, nil, newTestLogger())

	outcome, err := uc.UpdateUser(authedCtx("u1"), UpdateUserInput{DisplayName: "Alice"})

	if outcome.User != nil || outcome.Validation != nil {
		t.Fatalf("expected empty outcome, got %+v", outcome)
	}
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
}

func TestUserUsecase_DeleteMyAccount(t *testing.T) {
	t.Parallel()

	const caller = "user-1"

	t.Run("unauthenticated", func(t *testing.T) {
		t.Parallel()
		uc := NewUserUsecase(nil, &mockUserRepository{}, &mockUserRolesRepository{}, newTestLogger())
		assertUnauthenticated(t, uc.DeleteMyAccount(anonCtx()))
	})

	t.Run("non-admin caller is deleted without consulting the admin count", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{}
		roles := &mockUserRolesRepository{adminCount: 1}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		if err := uc.DeleteMyAccount(authedCtx(caller)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.deleteAuthCalls != 1 || repo.lastDeleteAuthID != caller {
			t.Fatalf("DeleteAuthUserTx: calls=%d id=%q, want 1 and %q", repo.deleteAuthCalls, repo.lastDeleteAuthID, caller)
		}
		if roles.countCalls != 0 {
			t.Fatalf("count=%d, want 0 for a non-admin caller", roles.countCalls)
		}
	})

	t.Run("admin caller that is not the last admin is deleted", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{}
		roles := &mockUserRolesRepository{isAdmin: true, adminCount: 2}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		if err := uc.DeleteMyAccount(authedCtx(caller)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.deleteAuthCalls != 1 {
			t.Fatalf("DeleteAuthUserTx calls=%d, want 1", repo.deleteAuthCalls)
		}
	})

	t.Run("last admin is forbidden", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{}
		roles := &mockUserRolesRepository{isAdmin: true, adminCount: 1}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		err := uc.DeleteMyAccount(authedCtx(caller))

		assertForbidden(t, err, "cannot delete the last admin account; promote another admin first")
		if repo.deleteAuthCalls != 0 {
			t.Fatalf("DeleteAuthUserTx must not run for the last admin, got %d calls", repo.deleteAuthCalls)
		}
		// A concurrent admin removal can invalidate the count without the advisory lock.
		if roles.lockCalls != 1 || roles.countCalls != 1 {
			t.Fatalf("lock=%d count=%d, want the admin count read once under the lock",
				roles.lockCalls, roles.countCalls)
		}
	})

	t.Run("advisory lock failure fails closed", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{}
		roles := &mockUserRolesRepository{isAdmin: true, adminCount: 2, lockErr: errors.New("boom")}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		err := uc.DeleteMyAccount(authedCtx(caller))

		assertInternalChain(t, err, "usecase: user: delete my account: count admins")
		if roles.hasRoleCalls != 0 || roles.countCalls != 0 {
			t.Fatalf("membership=%d count=%d, want neither once the lock could not be taken",
				roles.hasRoleCalls, roles.countCalls)
		}
		if repo.deleteAuthCalls != 0 {
			t.Fatalf("DeleteAuthUserTx calls = %d, want 0 once the lock could not be taken", repo.deleteAuthCalls)
		}
	})

	t.Run("advisory lock cancellation propagates unwrapped", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{}
		roles := &mockUserRolesRepository{lockErr: context.Canceled}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		assertCancelled(t, uc.DeleteMyAccount(authedCtx(caller)))
		if repo.deleteAuthCalls != 0 {
			t.Fatalf("DeleteAuthUserTx calls = %d, want 0", repo.deleteAuthCalls)
		}
	})

	t.Run("delete cancellation propagates unwrapped", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{deleteAuthErr: context.Canceled}
		uc := NewUserUsecase(nil, repo, &mockUserRolesRepository{}, newTestLogger())

		err := uc.DeleteMyAccount(authedCtx(caller))
		if err != context.Canceled {
			t.Fatalf("DeleteMyAccount error = %v, want unwrapped context.Canceled", err)
		}
	})

	t.Run("missing account is idempotent success", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{deleteAuthErr: repository.ErrNotFound}
		roles := &mockUserRolesRepository{}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		if err := uc.DeleteMyAccount(authedCtx(caller)); err != nil {
			t.Fatalf("expected nil (idempotent), got %v", err)
		}
	})

	t.Run("infrastructure error wraps as internal chain", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{deleteAuthErr: errors.New("boom")}
		roles := &mockUserRolesRepository{}
		uc := NewUserUsecase(nil, repo, roles, newTestLogger())

		assertInternalChain(t, uc.DeleteMyAccount(authedCtx(caller)), "usecase: user: delete my account")
	})

	t.Run("context cancellation propagates", func(t *testing.T) {
		t.Parallel()
		uc := NewUserUsecase(nil, &mockUserRepository{}, &mockUserRolesRepository{hasRoleErr: context.Canceled}, newTestLogger())
		assertCancelled(t, uc.DeleteMyAccount(authedCtx(caller)))
	})

	t.Run("missing guard deps fail safe", func(t *testing.T) {
		t.Parallel()
		repo := &mockUserRepository{}
		uc := NewUserUsecase(nil, repo, nil, newTestLogger())

		assertInternalChain(t, uc.DeleteMyAccount(authedCtx(caller)), "admin guard deps not configured")
		if repo.deleteAuthCalls != 0 {
			t.Fatalf("DeleteAuthUserTx must not run when guard deps are missing, got %d calls", repo.deleteAuthCalls)
		}
	})
}

func TestUserUsecase_DeleteMyAccount_ReadsMembershipInTx(t *testing.T) {
	t.Parallel()

	roles := &mockUserRolesRepository{}
	uc := NewUserUsecase(nil, &mockUserRepository{}, roles, newTestLogger())

	if err := uc.DeleteMyAccount(authedCtx("user-1")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if roles.hasRoleCalls != 1 || roles.lockCallsAtHasRole != 1 {
		t.Errorf("HasRoleTx calls = %d, lock calls at membership read = %d, want 1 each",
			roles.hasRoleCalls, roles.lockCallsAtHasRole)
	}
}
