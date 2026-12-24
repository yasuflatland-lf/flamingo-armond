package loader_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/loader"
	"backend/internal/repository"
)

type countingRepo struct {
	findByID            func(ctx context.Context, id string) (*domain.User, error)
	update              func(ctx context.Context, id string, patch repository.UserUpdate) (*domain.User, error)
	lastSignInByUserIDs func(ctx context.Context, ids []string) (map[string]*time.Time, error)
}

type emptyUserRoleRepoStub struct{}

func (emptyUserRoleRepoStub) HasRole(_ context.Context, _ string, _ domain.RoleName) (bool, error) {
	panic("emptyUserRoleRepoStub.HasRole not expected")
}
func (emptyUserRoleRepoStub) HasRoleTx(_ context.Context, _ repository.Tx, _ string, _ domain.RoleName) (bool, error) {
	panic("emptyUserRoleRepoStub.HasRoleTx not expected")
}
func (emptyUserRoleRepoStub) SetUserRolesTx(_ context.Context, _ repository.Tx, _ string, _ []string) error {
	panic("emptyUserRoleRepoStub.SetUserRolesTx not expected")
}
func (emptyUserRoleRepoStub) ListByUserIDs(_ context.Context, _ []string) (map[string][]*domain.Role, error) {
	return map[string][]*domain.Role{}, nil
}
func (emptyUserRoleRepoStub) CountAdmins(_ context.Context) (int64, error) {
	panic("emptyUserRoleRepoStub.CountAdmins not expected")
}
func (emptyUserRoleRepoStub) CountAdminsTx(_ context.Context, _ repository.Tx) (int64, error) {
	panic("emptyUserRoleRepoStub.CountAdminsTx not expected")
}
func (emptyUserRoleRepoStub) AcquireAdminRoleLockTx(_ context.Context, _ repository.Tx) error {
	panic("emptyUserRoleRepoStub.AcquireAdminRoleLockTx not expected")
}

func emptyUserRoleRepo() repository.UserRoleRepository {
	return emptyUserRoleRepoStub{}
}

type countingCardgroupRepo struct {
	findByIDs func(ctx context.Context, ids []string) (map[string]*domain.Cardgroup, error)
}

type countingCardRepo struct {
	findByIDs func(ctx context.Context, ids []string) (map[string]*domain.Card, error)
}

func (r *countingCardgroupRepo) FindByID(_ context.Context, _ string) (*domain.Cardgroup, error) {
	panic("countingCardgroupRepo.FindByID not configured")
}
func (r *countingCardgroupRepo) FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Cardgroup, error) {
	if r.findByIDs == nil {
		panic("countingCardgroupRepo.FindByIDs not configured")
	}
	return r.findByIDs(ctx, ids)
}
func (r *countingCardgroupRepo) CreateTx(_ context.Context, _ repository.Tx, _ *domain.Cardgroup) error {
	panic("countingCardgroupRepo.CreateTx not configured")
}
func (r *countingCardgroupRepo) CountByOwnerTx(_ context.Context, _ repository.Tx, _ string) (int64, error) {
	panic("countingCardgroupRepo.CountByOwnerTx not configured")
}
func (r *countingCardgroupRepo) AcquireUserCardgroupLockTx(_ context.Context, _ repository.Tx, _ string) error {
	panic("countingCardgroupRepo.AcquireUserCardgroupLockTx not configured")
}
func (r *countingCardgroupRepo) Update(_ context.Context, _ string, _ repository.CardgroupUpdate) (*domain.Cardgroup, error) {
	panic("countingCardgroupRepo.Update not configured")
}
func (r *countingCardgroupRepo) Delete(_ context.Context, _ string) error {
	panic("countingCardgroupRepo.Delete not configured")
}
func (r *countingCardgroupRepo) FindPageByOwner(
	_ context.Context,
	_ string,
	_ *repository.CardgroupCursor,
	_ int,
	_ *string,
) ([]*domain.Cardgroup, error) {
	panic("countingCardgroupRepo.FindPageByOwner not configured")
}

func (r *countingCardgroupRepo) CountByOwnerMatching(ctx context.Context, ownerID string, search *string) (int64, error) {
	panic("unexpected count")
}
func emptyCardgroupRepo() *countingCardgroupRepo {
	return &countingCardgroupRepo{
		findByIDs: func(_ context.Context, _ []string) (map[string]*domain.Cardgroup, error) {
			return map[string]*domain.Cardgroup{}, nil
		},
	}
}

func (r *countingCardRepo) FindByID(_ context.Context, _ string) (*domain.Card, error) {
	panic("countingCardRepo.FindByID not configured")
}
func (r *countingCardRepo) LockSwipeTargetTx(_ context.Context, _ repository.Tx, _ string, _ domain.CardgroupID, _ domain.UserID) (repository.SwipeTarget, error) {
	panic("countingCardRepo.LockSwipeTargetTx not configured")
}
func (r *countingCardRepo) FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Card, error) {
	if r.findByIDs == nil {
		panic("countingCardRepo.FindByIDs not configured")
	}
	return r.findByIDs(ctx, ids)
}
func (r *countingCardRepo) FindPageByCardgroup(
	_ context.Context, _ string,
	_ *repository.CardCursor,
	_ int,
	_ *string,
) ([]*domain.Card, error) {
	panic("countingCardRepo.FindPageByCardgroup not configured")
}

func (r *countingCardRepo) CountByCardgroup(ctx context.Context, cardgroupID string, search *string) (int64, error) {
	panic("unexpected count")
}
func (r *countingCardRepo) Create(_ context.Context, _ *domain.Card) error {
	panic("countingCardRepo.Create not configured")
}
func (r *countingCardRepo) Update(_ context.Context, _ string, _ repository.CardUpdate) (*domain.Card, error) {
	panic("countingCardRepo.Update not configured")
}
func (r *countingCardRepo) Delete(_ context.Context, _ string) error {
	panic("countingCardRepo.Delete not configured")
}
func (r *countingCardRepo) DeleteByIDs(_ context.Context, _ string, _ []string) (int64, error) {
	panic("countingCardRepo.DeleteByIDs not configured")
}
func (r *countingCardRepo) UpsertManyTx(_ context.Context, _ repository.Tx, _ []*domain.Card) (repository.UpsertManyTxResult, error) {
	panic("countingCardRepo.UpsertManyTx not configured")
}

func (r *countingCardRepo) UpsertManyKeepPositionTx(_ context.Context, _ repository.Tx, _ []*domain.Card) (repository.UpsertManyTxResult, error) {
	panic("countingCardRepo.UpsertManyKeepPositionTx not configured")
}
func (r *countingCardRepo) FoldFrontCaseToTx(_ context.Context, _ repository.Tx, _ string, _ []string) (int64, error) {
	panic("countingCardRepo.FoldFrontCaseToTx not configured")
}
func (r *countingCardRepo) FindByCardgroupAndFront(_ context.Context, _, _ string) (*domain.Card, error) {
	panic("countingCardRepo.FindByCardgroupAndFront not configured")
}
func (r *countingCardRepo) CountMatchingFrontsFold(_ context.Context, _ string, _ []string) (int64, error) {
	panic("countingCardRepo.CountMatchingFrontsFold not configured")
}

func emptyCardRepo() *countingCardRepo {
	return &countingCardRepo{
		findByIDs: func(_ context.Context, _ []string) (map[string]*domain.Card, error) {
			return map[string]*domain.Card{}, nil
		},
	}
}

func (r *countingRepo) FindByID(ctx context.Context, id string) (*domain.User, error) {
	if r.findByID == nil {
		panic("countingRepo.FindByID not configured")
	}
	return r.findByID(ctx, id)
}

func (r *countingRepo) Update(ctx context.Context, id string, patch repository.UserUpdate) (*domain.User, error) {
	if r.update == nil {
		panic("countingRepo.Update not configured")
	}
	return r.update(ctx, id, patch)
}

func (r *countingRepo) UpdateTxVersioned(_ context.Context, _ repository.Tx, _ string, _ repository.UserUpdate, _ int64) error {
	panic("countingRepo.UpdateTxVersioned not configured")
}

func (r *countingRepo) FindCursor(_ context.Context, _ string) (*repository.UserCursor, error) {
	panic("countingRepo.FindCursor not configured")
}

func (r *countingRepo) ListPage(
	_ context.Context,
	_ *repository.UserCursor,
	_ int,
	_ *string,
) ([]*domain.User, error) {
	panic("countingRepo.ListPage not configured")
}

func (r *countingRepo) CountMatching(ctx context.Context, search *string) (int64, error) {
	panic("unexpected count")
}

func (r *countingRepo) DeleteAuthUserTx(_ context.Context, _ repository.Tx, _ string) error {
	panic("countingRepo.DeleteAuthUserTx not configured")
}

func (r *countingRepo) AuthUserExists(_ context.Context, _ string) (bool, error) {
	panic("countingRepo.AuthUserExists not configured")
}

func (r *countingRepo) LastSignInByUserIDs(ctx context.Context, ids []string) (map[string]*time.Time, error) {
	if r.lastSignInByUserIDs == nil {
		panic("countingRepo.LastSignInByUserIDs not configured")
	}
	return r.lastSignInByUserIDs(ctx, ids)
}

func (r *countingRepo) SetLastViewedCardgroup(_ context.Context, _, _ string) error {
	panic("countingRepo.SetLastViewedCardgroup not configured")
}

type countingUserPreferenceRepo struct {
	findByUserIDs func(ctx context.Context, userIDs []string) ([]*domain.UserPreference, error)
}

func (r *countingUserPreferenceRepo) FindByUserIDs(ctx context.Context, userIDs []string) ([]*domain.UserPreference, error) {
	if r.findByUserIDs == nil {
		panic("countingUserPreferenceRepo.FindByUserIDs not configured")
	}
	return r.findByUserIDs(ctx, userIDs)
}

func (r *countingUserPreferenceRepo) UpsertLastViewedCardgroup(_ context.Context, _ domain.UserID, _ domain.CardgroupID) error {
	panic("countingUserPreferenceRepo.UpsertLastViewedCardgroup not configured")
}

func (r *countingUserPreferenceRepo) UpsertLearnDisplayMode(_ context.Context, _, _ string) error {
	panic("countingUserPreferenceRepo.UpsertLearnDisplayMode not configured")
}

func (r *countingUserPreferenceRepo) UpsertNewCardRatio(_ context.Context, _ string, _, _ int) error {
	panic("countingUserPreferenceRepo.UpsertNewCardRatio not configured")
}

func emptyUserPreferenceRepo() *countingUserPreferenceRepo {
	return &countingUserPreferenceRepo{
		findByUserIDs: func(_ context.Context, _ []string) ([]*domain.UserPreference, error) {
			return []*domain.UserPreference{}, nil
		},
	}
}

func TestMiddleware_For_Roundtrip(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	var receivedKeys atomic.Value
	repo := &countingRepo{
		lastSignInByUserIDs: func(_ context.Context, ids []string) (map[string]*time.Time, error) {
			calls.Add(1)
			receivedKeys.Store(append([]string(nil), ids...))
			return map[string]*time.Time{}, nil
		},
	}

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	c := e.NewContext(req, httptest.NewRecorder())

	var got *loader.Loaders
	handler := func(c *echo.Context) error {
		got = loader.For(c.Request().Context())
		return nil
	}
	if err := loader.Middleware(repo, emptyUserRoleRepo(), emptyCardgroupRepo(), emptyCardRepo(), emptyUserPreferenceRepo(), nil)(handler)(c); err != nil {
		t.Fatalf("middleware: %v", err)
	}
	if got == nil {
		t.Fatalf("loader.For returned nil; middleware did not install Loaders")
	}
	if got.Cardgroup == nil {
		t.Fatalf("Loaders.Cardgroup is nil")
	}
	if got.UserCardFSRS != nil {
		t.Fatalf("Loaders.UserCardFSRS is not nil without a viewer or reader")
	}
	if got.LastSignInByUserID == nil {
		t.Fatalf("Loaders.LastSignInByUserID is nil")
	}
	if _, err := got.LastSignInByUserID.Load(context.Background(), "u-1")(); err != nil {
		t.Fatalf("LastSignInByUserID.Load: %v", err)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("LastSignInByUserIDs calls = %d, want 1 (Middleware must forward userRepo)", n)
	}
	keys, _ := receivedKeys.Load().([]string)
	if len(keys) != 1 || keys[0] != "u-1" {
		t.Fatalf("LastSignInByUserIDs keys = %v, want [u-1]", keys)
	}
}

func TestMiddleware_InstallsViewerScopedUserCardFSRS(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		viewer string
	}{
		{name: "authenticated", viewer: "viewer-1"},
		{name: "anonymous"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var receivedUserID atomic.Value
			repo := &countingUserCardFSRSRepo{
				findByUserAndCardIDs: func(_ context.Context, userID string, _ []string) (map[string]*domain.UserCardFSRS, error) {
					receivedUserID.Store(userID)
					return map[string]*domain.UserCardFSRS{}, nil
				},
			}
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.viewer != "" {
				req = req.WithContext(auth.ContextWithUser(req.Context(), &auth.AuthUser{Sub: tt.viewer}))
			}
			c := e.NewContext(req, httptest.NewRecorder())

			var got *loader.Loaders
			handler := func(c *echo.Context) error {
				got = loader.For(c.Request().Context())
				return nil
			}
			if err := loader.Middleware(emptyUserRepo(), emptyUserRoleRepo(), emptyCardgroupRepo(), emptyCardRepo(), emptyUserPreferenceRepo(), repo)(handler)(c); err != nil {
				t.Fatalf("middleware: %v", err)
			}
			if got == nil {
				t.Fatalf("loader.For returned nil; middleware did not install Loaders")
			}
			if tt.viewer == "" {
				if got.UserCardFSRS != nil {
					t.Fatalf("Loaders.UserCardFSRS is not nil without a viewer")
				}
				return
			}
			if got.UserCardFSRS == nil {
				t.Fatalf("Loaders.UserCardFSRS is nil for an authenticated viewer")
			}
			if _, err := got.UserCardFSRS.Load(context.Background(), "card-1")(); err != nil {
				t.Fatalf("UserCardFSRS.Load: %v", err)
			}
			if userID := receivedUserID.Load(); userID != tt.viewer {
				t.Fatalf("FindByUserAndCardIDs userID = %v, want %q", userID, tt.viewer)
			}
		})
	}
}

func TestFor_NoLoaders_ReturnsNil(t *testing.T) {
	t.Parallel()
	if l := loader.For(context.Background()); l != nil {
		t.Fatalf("expected nil from bare context, got %+v", l)
	}
}
