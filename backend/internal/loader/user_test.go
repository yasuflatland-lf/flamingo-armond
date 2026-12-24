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
	repository.UserRepository
	lastSignInByUserIDs func(ctx context.Context, ids []string) (map[string]*time.Time, error)
}

func (r *countingRepo) LastSignInByUserIDs(ctx context.Context, ids []string) (map[string]*time.Time, error) {
	return r.lastSignInByUserIDs(ctx, ids)
}

type emptyUserRoleRepoStub struct {
	repository.UserRoleRepository
}

func (emptyUserRoleRepoStub) ListByUserIDs(_ context.Context, _ []string) (map[string][]*domain.Role, error) {
	return map[string][]*domain.Role{}, nil
}

func emptyUserRoleRepo() repository.UserRoleRepository {
	return emptyUserRoleRepoStub{}
}

type countingCardgroupRepo struct {
	repository.CardgroupRepository
	findByIDs func(ctx context.Context, ids []string) (map[string]*domain.Cardgroup, error)
}

func (r *countingCardgroupRepo) FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Cardgroup, error) {
	return r.findByIDs(ctx, ids)
}

func emptyCardgroupRepo() *countingCardgroupRepo {
	return &countingCardgroupRepo{
		findByIDs: func(_ context.Context, _ []string) (map[string]*domain.Cardgroup, error) {
			return map[string]*domain.Cardgroup{}, nil
		},
	}
}

type countingCardRepo struct {
	repository.CardReadRepository
	findByIDs func(ctx context.Context, ids []string) (map[string]*domain.Card, error)
}

func (r *countingCardRepo) FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Card, error) {
	return r.findByIDs(ctx, ids)
}

func emptyCardRepo() *countingCardRepo {
	return &countingCardRepo{
		findByIDs: func(_ context.Context, _ []string) (map[string]*domain.Card, error) {
			return map[string]*domain.Card{}, nil
		},
	}
}

type countingUserPreferenceRepo struct {
	repository.UserPreferenceRepository
	findByUserIDs func(ctx context.Context, userIDs []string) ([]*domain.UserPreference, error)
}

func (r *countingUserPreferenceRepo) FindByUserIDs(ctx context.Context, userIDs []string) ([]*domain.UserPreference, error) {
	return r.findByUserIDs(ctx, userIDs)
}

func emptyUserPreferenceRepo() *countingUserPreferenceRepo {
	return &countingUserPreferenceRepo{
		findByUserIDs: func(_ context.Context, _ []string) ([]*domain.UserPreference, error) {
			return []*domain.UserPreference{}, nil
		},
	}
}

type countingUserCardFSRSRepo struct {
	findByUserAndCardIDs func(ctx context.Context, userID string, ids []string) (map[string]*domain.UserCardFSRS, error)
}

func (r *countingUserCardFSRSRepo) FindByUserAndCardIDs(ctx context.Context, userID string, ids []string) (map[string]*domain.UserCardFSRS, error) {
	return r.findByUserAndCardIDs(ctx, userID, ids)
}

func emptyUserRepo() *countingRepo {
	return &countingRepo{}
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
