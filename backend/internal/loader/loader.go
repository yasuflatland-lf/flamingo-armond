package loader

import (
	"context"
	"errors"
	"time"

	"github.com/graph-gophers/dataloader/v7"
	"github.com/labstack/echo/v5"
	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
)

// batchWait is how long a loader collects keys after the first Load.
const batchWait = 2 * time.Millisecond

func newBatchedLoader[V any](fn dataloader.BatchFunc[string, V]) *dataloader.Loader[string, V] {
	return dataloader.NewBatchedLoader(fn, dataloader.WithWait[string, V](batchWait))
}

// ErrNotFound is the loader-layer sentinel wrapped for a key absent from a batch
// result. It lets the presentation layer (resolver) branch on a missing key via
// errors.Is without importing the infrastructure repository package. The
// repository keeps its own repository.ErrNotFound for method-level not-found
// results; this sentinel is distinct and scoped to loader batch output.
var ErrNotFound = errors.New("loader: not found")

// newMapKeyedBatch builds a DataLoader batch function for an aggregate whose
// repository exposes a map-keyed FindByIDs-style lookup. load maps the requested
// keys to a map[id]*V; the returned batch function resolves each key to its loaded
// value, or to eris.Wrapf(ErrNotFound, "<label> <key>") when the id is
// absent from the map. label is the caller-supplied aggregate name used in the
// not-found wrap — the shared helper holds no fixed prefix so the error context
// stays caller-owned (see .claude/rules/error-wrapping.md).
//
// Callers MUST pass a closure that invokes their repository lazily
// (func(ctx, keys) { return repo.FindByIDs(ctx, keys) }), never a bound
// repo.FindByIDs method value. New constructs every batch function eagerly —
// including with nil repositories in tests that do not exercise a given loader —
// and a bound method value on a nil interface panics at construction time
// (see .claude/rules/go-library-gotchas.md "Method dispatch on a nil pointer panics").
func newMapKeyedBatch[V any](load func(context.Context, []string) (map[string]*V, error), label string) dataloader.BatchFunc[string, *V] {
	return func(ctx context.Context, keys []string) []*dataloader.Result[*V] {
		out := make([]*dataloader.Result[*V], len(keys))

		// Defensive: dataloader normally never invokes the batch fn with an
		// empty key slice, but the GORM "WHERE id IN ()" gotcha would turn
		// such a call into a full-table scan. Short-circuit instead.
		if len(keys) == 0 {
			return out
		}

		byID, err := load(ctx, keys)
		if err != nil {
			for i := range keys {
				out[i] = &dataloader.Result[*V]{Error: err}
			}
			return out
		}

		for i, k := range keys {
			if v, ok := byID[k]; ok {
				out[i] = &dataloader.Result[*V]{Data: v}
				continue
			}
			out[i] = &dataloader.Result[*V]{
				Error: eris.Wrapf(ErrNotFound, "%s %s", label, k),
			}
		}
		return out
	}
}

// userCardFSRSReader is the narrow interface the loader needs from the
// UserCardFSRS repository. The loader only calls FindByUserAndCardIDs; it
// never calls UpsertTx, so only that method is listed here.
type userCardFSRSReader interface {
	FindByUserAndCardIDs(ctx context.Context, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error)
}

type contextKey struct{}

type Loaders struct {
	RoleByUserID       *RoleByUserIDLoader
	LastSignInByUserID *LastSignInByUserIDLoader
	Cardgroup          *dataloader.Loader[string, *domain.Cardgroup]
	Card               *dataloader.Loader[string, *domain.Card]
	UserCardFSRS       *dataloader.Loader[string, *domain.UserCardFSRS]
	UserPreference     *UserPreferenceLoader
}

func New(userRepo repository.UserRepository, userRoleRepo repository.UserRoleRepository, cardgroupRepo repository.CardgroupRepository, cardRepo repository.CardReadRepository, userPreferenceRepo repository.UserPreferenceRepository) *Loaders {
	return &Loaders{
		RoleByUserID:       newBatchedLoader(roleByUserIDBatchFunc(userRoleRepo)),
		LastSignInByUserID: newBatchedLoader(lastSignInByUserIDBatchFunc(userRepo)),
		Cardgroup:          newBatchedLoader(cardgroupBatchFunc(cardgroupRepo)),
		Card:               newBatchedLoader(cardBatchFunc(cardRepo)),
		UserPreference:     NewUserPreferenceLoader(userPreferenceRepo),
	}
}

func NewWithUserCardFSRS(
	userRepo repository.UserRepository,
	userRoleRepo repository.UserRoleRepository,
	cardgroupRepo repository.CardgroupRepository,
	cardRepo repository.CardReadRepository,
	userPreferenceRepo repository.UserPreferenceRepository,
	userCardFSRSRepo userCardFSRSReader,
	viewer string,
) *Loaders {
	loaders := New(userRepo, userRoleRepo, cardgroupRepo, cardRepo, userPreferenceRepo)
	if userCardFSRSRepo != nil && viewer != "" {
		loaders.UserCardFSRS = newBatchedLoader(userCardFSRSBatchFunc(userCardFSRSRepo, viewer))
	}
	return loaders
}

// Middleware installs a fresh Loaders per request so batching and caching do
// not bleed across requests. It reads the viewer from auth.UserFrom, so it must
// run after the auth middleware; with no viewer (or a nil userCardFSRSRepo)
// Loaders.UserCardFSRS stays nil.
func Middleware(
	userRepo repository.UserRepository,
	userRoleRepo repository.UserRoleRepository,
	cardgroupRepo repository.CardgroupRepository,
	cardRepo repository.CardReadRepository,
	userPreferenceRepo repository.UserPreferenceRepository,
	userCardFSRSRepo userCardFSRSReader,
) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			viewer := ""
			if user := auth.UserFrom(c.Request().Context()); user != nil {
				viewer = user.Sub
			}
			ctx := context.WithValue(c.Request().Context(), contextKey{}, NewWithUserCardFSRS(
				userRepo, userRoleRepo, cardgroupRepo, cardRepo, userPreferenceRepo, userCardFSRSRepo, viewer,
			))
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

// For returns the per-request Loaders set by Middleware, or nil if Middleware
// did not run.
func For(ctx context.Context) *Loaders {
	l, _ := ctx.Value(contextKey{}).(*Loaders)
	return l
}

// WithContext stores loaders in ctx and returns the enriched context. Use
// this in tests to inject a Loaders without going through the Echo middleware.
func WithContext(ctx context.Context, l *Loaders) context.Context {
	return context.WithValue(ctx, contextKey{}, l)
}
