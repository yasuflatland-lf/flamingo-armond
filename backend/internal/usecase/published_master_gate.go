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

type publishedMasterFinder interface {
	FindPublishedByID(ctx context.Context, id string) (*domain.MasterCardgroup, error)
}

type publishedMasterGate struct{ finder publishedMasterFinder }

func newPublishedMasterGate(f publishedMasterFinder) publishedMasterGate {
	if f == nil {
		panic("usecase: published master gate: finder is required")
	}
	return publishedMasterGate{finder: f}
}

// verify treats unknown, draft and empty decks as missing so learner catalog
// calls cannot disclose hidden decks. Each caller supplies its own error prefix.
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

// withPublishedMaster authenticates the caller and uses the same not-found
// outcome if the deck loses visibility between verification and the delegate's recheck.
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
