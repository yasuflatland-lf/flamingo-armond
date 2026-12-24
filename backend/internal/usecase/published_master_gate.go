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
	FindPublishedByID(ctx context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
}

// Learners must not be able to distinguish draft or empty decks from unknown IDs.
type publishedMasterGate struct{ finder publishedMasterFinder }

func newPublishedMasterGate(f publishedMasterFinder) publishedMasterGate {
	if f == nil {
		panic("usecase: published master gate: finder is required")
	}
	return publishedMasterGate{finder: f}
}

func (g publishedMasterGate) verify(ctx context.Context, id, opPrefix string) (*domain.MasterCardgroup, bool, error) {
	deck, err := g.finder.FindPublishedByID(ctx, domain.MasterCardgroupID(id))
	if errors.Is(err, repository.ErrNotFound) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, wrapInfraErr(err, opPrefix)
	}
	return deck, false, nil
}

// A deck can be unpublished or emptied between the visibility check and the write.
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
