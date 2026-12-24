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

func (g publishedMasterGate) verify(ctx context.Context, rawID, opPrefix string) (*domain.MasterCardgroup, bool, error) {
	id, ok := domain.ParseID[domain.MasterCardgroupID](rawID)
	if !ok {
		return nil, true, nil
	}
	deck, err := g.finder.FindPublishedByID(ctx, id)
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
	ctx context.Context, gate publishedMasterGate, rawMasterID, op, delegate string, notFound O,
	run func(context.Context, domain.MasterCardgroupID, domain.UserID) (O, error),
) (O, error) {
	var zero O
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return zero, err
	}
	deck, missing, err := gate.verify(ctx, rawMasterID, op+": verify published")
	if err != nil {
		return zero, err
	}
	if missing {
		return notFound, nil
	}
	out, err := run(ctx, deck.ID, domain.UserID(caller.Sub))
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
