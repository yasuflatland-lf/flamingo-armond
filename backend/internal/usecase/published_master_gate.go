package usecase

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// publishedMasterFinder looks up a master deck within the learner catalog.
type publishedMasterFinder interface {
	FindPublishedByID(ctx context.Context, id string) (*domain.MasterCardgroup, error)
}

// publishedMasterGate enforces the learner catalog's non-disclosure rule.
// FindPublishedByID returns repository.ErrNotFound for unknown IDs, DRAFT decks,
// and published decks with zero cards. The gate turns all three into one
// not-found signal so learner calls never disclose a draft or an empty deck.
// Each caller maps that signal to its own outcome's NotFound flag, GraphQL
// null, or a ValidationError.
type publishedMasterGate struct{ finder publishedMasterFinder }

// newPublishedMasterGate panics on a nil finder so a wiring bug fails at startup.
func newPublishedMasterGate(f publishedMasterFinder) publishedMasterGate {
	if f == nil {
		panic("usecase: published master gate: finder is required")
	}
	return publishedMasterGate{finder: f}
}

// verify returns the visible deck or sets the not-found flag. For other errors,
// wrapInfraErr passes context errors through unwrapped and wraps the rest with
// the caller's opPrefix so the logged error chain names the operation that ran.
func (g publishedMasterGate) verify(ctx context.Context, id, opPrefix string) (*domain.MasterCardgroup, bool, error) {
	deck, err := g.finder.FindPublishedByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, wrapInfraErr(err, opPrefix)
	}
	return deck, false, nil
}

// withPublishedMaster first authenticates the caller with requireCallerSub, then
// calls gate.verify with op+": verify published". A miss returns notFound
// without calling run. On a hit, run receives the authenticated caller's ID
// and must return delegate errors unmodified.
//
// Success returns run's output. Context errors pass through without additional
// wrapping. The next check maps repository.ErrCardgroupOwnerNotFound to
// ucerr.ErrUnauthenticated before testing repository.ErrNotFound so a deleted
// owner account is handled as an authentication failure.
//
// A delegate's repository.ErrNotFound returns the same notFound outcome as a
// gate miss. Copy and merge re-read the catalog-visible master under FOR SHARE
// in their transaction and check the cards they consume. A deck unpublished or
// emptied between the gate and the write therefore yields the same outcome.
// Read-only preview rechecks catalog visibility without taking the write-path
// lock. Any remaining error is wrapped with eris.Wrap(err, op+": "+delegate).
func withPublishedMaster[O any](
	ctx context.Context, gate publishedMasterGate, masterID, op, delegate string, notFound O,
	run func(context.Context, domain.UserID) (O, error),
) (O, error) {
	var zero O
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return zero, err
	}
	_, missing, err := gate.verify(ctx, masterID, op+": verify published")
	if err != nil {
		return zero, err
	}
	if missing {
		return notFound, nil
	}
	out, err := run(ctx, domain.UserID(caller.Sub))
	switch {
	case err == nil:
		return out, nil
	case isContextDone(err):
		return zero, err
	case errors.Is(err, repository.ErrCardgroupOwnerNotFound):
		return zero, ucerr.ErrUnauthenticated
	case errors.Is(err, repository.ErrNotFound):
		return notFound, nil
	default:
		return zero, eris.Wrap(err, op+": "+delegate)
	}
}
