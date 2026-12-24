package usecase

import (
	"context"
	"errors"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type CardgroupRepository interface {
	FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error)
	FindPageByOwner(
		ctx context.Context,
		ownerID domain.UserID,
		after *repository.CardgroupCursor,
		first int,
		search *string,
	) ([]*domain.Cardgroup, error)
	CountByOwnerMatching(ctx context.Context, ownerID domain.UserID, search *string) (int64, error)
	CountByOwnerTx(ctx context.Context, tx repository.Tx, ownerID domain.UserID) (int64, error)
	CreateTx(ctx context.Context, tx repository.Tx, cg *domain.Cardgroup) error
	AcquireUserCardgroupLockTx(ctx context.Context, tx repository.Tx, userID domain.UserID) error
	Update(ctx context.Context, id domain.CardgroupID, patch repository.CardgroupUpdate) (*domain.Cardgroup, error)
	Delete(ctx context.Context, id domain.CardgroupID) error
}

var cardgroupOrdering = cursorOrderingOf(repository.CardgroupPageOrder)

type CardgroupConnectionInput struct {
	First  *int
	After  *PageCursor
	Search *string
}

type CardgroupUsecase interface {
	Cardgroup(ctx context.Context, id string) (*domain.Cardgroup, error)
	Create(ctx context.Context, in CreateCardgroupInput) (CreateCardgroupOutcome, error)
	Update(ctx context.Context, id string, in UpdateCardgroupInput) (UpdateCardgroupOutcome, error)
	Delete(ctx context.Context, id string) error
	ListCardgroupsByOwnerConnection(ctx context.Context, in CardgroupConnectionInput) (*Connection[*domain.Cardgroup], error)
}

type cardgroupUsecase struct {
	clock Clock
	repo  CardgroupRepository
	roles AdminRoleTxReader
	tx    repository.TxRunner
}

func NewCardgroupUsecase(tx repository.TxRunner, repo CardgroupRepository, roles AdminRoleTxReader) CardgroupUsecase {
	if roles == nil {
		panic("usecase: cardgroup: admin role reader is required")
	}
	return &cardgroupUsecase{clock: systemClock{}, repo: repo, roles: roles, tx: tx}
}

func (u *cardgroupUsecase) Cardgroup(ctx context.Context, id string) (*domain.Cardgroup, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return nil, err
	}
	groupID, ok := domain.ParseID[domain.CardgroupID](id)
	if !ok {
		return nil, nil
	}
	cg, err := u.repo.FindByID(ctx, groupID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil
		}
		return nil, wrapInfraErr(err, "usecase: cardgroup: find by id")
	}
	if !cg.IsOwnedBy(domain.UserID(user.Sub)) {
		// Distinguishing foreign cardgroups from missing ones would reveal their existence.
		return nil, nil
	}
	return cg, nil
}

type CreateCardgroupInput struct{ Name string }

type CreateCardgroupOutcome struct {
	Cardgroup    *domain.Cardgroup
	Validation   *InputValidationInfo
	LimitReached *CardgroupLimitInfo
}

type CardgroupLimitInfo struct {
	Limit   int
	Current int
}

func (u *cardgroupUsecase) Create(ctx context.Context, in CreateCardgroupInput) (CreateCardgroupOutcome, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return CreateCardgroupOutcome{}, err
	}

	name, nameErr := domain.ParseCardgroupName(in.Name)
	info, err := liftValidationErr(translateCardgroupNameErr(nameErr))
	if err != nil {
		return CreateCardgroupOutcome{}, err
	}
	if info != nil {
		return CreateCardgroupOutcome{Validation: info}, nil
	}

	now := u.clock.Now().UTC()
	cg, err := domain.NewCardgroup(domain.UserID(user.Sub), name, now)
	if err != nil {
		return CreateCardgroupOutcome{}, wrapInfraErr(err, "usecase: cardgroup: new cardgroup")
	}

	var limit *CardgroupLimitInfo
	err = runInTx(ctx, u.tx, func(tx repository.Tx) error {
		quota, err := admitNewCardgroupTx(ctx, tx, u.repo, u.roles, cg.OwnerID)
		if err != nil {
			return err
		}
		if limit = cardgroupLimitInfo(quota); limit != nil {
			return nil
		}
		return u.repo.CreateTx(ctx, tx, cg)
	})
	if err != nil {
		// A JWT can outlive the account, so the client needs to sign the user out.
		if errors.Is(err, repository.ErrCardgroupOwnerNotFound) {
			return CreateCardgroupOutcome{}, ucerr.ErrUnauthenticated
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			info, lerr := liftValidationErr(translated)
			if lerr != nil {
				return CreateCardgroupOutcome{}, lerr
			}
			return CreateCardgroupOutcome{Validation: info}, nil
		}
		return CreateCardgroupOutcome{}, wrapInfraErr(err, "usecase: cardgroup: create")
	}
	if limit != nil {
		return CreateCardgroupOutcome{LimitReached: limit}, nil
	}
	return CreateCardgroupOutcome{Cardgroup: cg}, nil
}

type UpdateCardgroupInput struct{ Name *string }

type UpdateCardgroupOutcome struct {
	Cardgroup  *domain.Cardgroup
	Validation *InputValidationInfo
}

func (u *cardgroupUsecase) Update(ctx context.Context, id string, in UpdateCardgroupInput) (UpdateCardgroupOutcome, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return UpdateCardgroupOutcome{}, err
	}

	groupID, ok := domain.ParseID[domain.CardgroupID](id)
	if !ok {
		info, err := liftValidationErr(cardgroupNotFound("id"))
		return UpdateCardgroupOutcome{Validation: info}, err
	}
	existing, err := findOwnedCardgroup(ctx, u.repo, groupID, domain.UserID(user.Sub), cardgroupNotFound("id"))
	if err != nil {
		info, err := liftValidationErr(err)
		return UpdateCardgroupOutcome{Validation: info}, err
	}

	if in.Name == nil {
		return UpdateCardgroupOutcome{Cardgroup: existing}, nil
	}

	name, nameErr := domain.ParseCardgroupName(*in.Name)
	info, err := liftValidationErr(translateCardgroupNameErr(nameErr))
	if err != nil {
		return UpdateCardgroupOutcome{}, err
	}
	if info != nil {
		return UpdateCardgroupOutcome{Validation: info}, nil
	}

	if err := existing.Rename(name); err != nil {
		return UpdateCardgroupOutcome{}, wrapInfraErr(err, "usecase: cardgroup: rename")
	}

	nameStr := existing.Name.String()
	updated, err := u.repo.Update(ctx, groupID, repository.CardgroupUpdate{Name: &nameStr})
	if err != nil {
		if translated := translateTextLengthViolation(err); translated != nil {
			info, lerr := liftValidationErr(translated)
			if lerr != nil {
				return UpdateCardgroupOutcome{}, lerr
			}
			return UpdateCardgroupOutcome{Validation: info}, nil
		}
		return UpdateCardgroupOutcome{}, wrapInfraErr(err, "usecase: cardgroup: update")
	}
	return UpdateCardgroupOutcome{Cardgroup: updated}, nil
}

func (u *cardgroupUsecase) Delete(ctx context.Context, id string) error {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return err
	}

	groupID, ok := domain.ParseID[domain.CardgroupID](id)
	if !ok {
		return cardgroupNotFound("id")
	}
	if err := authorizeOwnedCardgroup(ctx, u.repo, groupID, domain.UserID(user.Sub), cardgroupNotFound("id")); err != nil {
		return err
	}

	if err := u.repo.Delete(ctx, groupID); err != nil {
		return wrapInfraErr(err, "usecase: cardgroup: delete")
	}
	return nil
}

func (u *cardgroupUsecase) ListCardgroupsByOwnerConnection(
	ctx context.Context, in CardgroupConnectionInput,
) (*Connection[*domain.Cardgroup], error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return nil, err
	}

	first, err := resolveRelayPage(in.First, in.After, resolveStandardPageSize)
	if err != nil {
		return nil, err
	}

	ownerID := domain.UserID(user.Sub)
	after, err := u.resolveCardgroupCursor(ctx, in.After, ownerID, "after")
	if err != nil {
		return nil, err
	}

	return buildConnection(first, after != nil, connectionSpec[*domain.Cardgroup]{
		ordering: cardgroupOrdering,
		id:       func(cg *domain.Cardgroup) string { return string(cg.ID) },
		orderKey: func(cg *domain.Cardgroup) (id, key string, ok bool) {
			if cg == nil {
				return "", "", false
			}
			return string(cg.ID), cardgroupOrderKey(cg), true
		},
	}, func(want int) ([]*domain.Cardgroup, error) {
		rows, e := u.repo.FindPageByOwner(
			ctx, ownerID, after, want, in.Search,
		)
		if e != nil {
			return nil, wrapInfraErr(e, "usecase: cardgroup: find page by owner")
		}
		return rows, nil
	}, func(ctx context.Context) (int64, error) {
		total, err := u.repo.CountByOwnerMatching(ctx, ownerID, in.Search)
		if err != nil {
			return 0, wrapInfraErr(err, "usecase: cardgroup: count by owner")
		}
		return total, nil
	})
}

func cardgroupOrderKey(cg *domain.Cardgroup) string {
	return encodeTimeOrderKey(cg.UpdatedAt)
}

func applyCardgroupOrderKey(c *repository.CardgroupCursor, key string) error {
	t, err := decodeTimeOrderKey(key)
	if err != nil {
		return err
	}
	c.UpdatedAt = &t
	return nil
}

// The timestamp captured in a v2 cursor keeps edits between page requests from moving the bookmark.
// Older clients need the fallback despite the risk of skipped or repeated rows when updated_at changes.
// Even v2 cursors need an ownership check to prevent probing for foreign cardgroups.
func (u *cardgroupUsecase) resolveCardgroupCursor(
	ctx context.Context,
	after *PageCursor,
	ownerID domain.UserID,
	field string,
) (*repository.CardgroupCursor, error) {
	return resolveHydratedCursor(ctx, after, field, cursorHydration[*domain.Cardgroup, repository.CardgroupCursor]{
		ordering: cardgroupOrdering,
		find: func(ctx context.Context, id string) (*domain.Cardgroup, error) {
			groupID, ok := domain.ParseID[domain.CardgroupID](id)
			if !ok {
				return nil, repository.ErrNotFound
			}
			return u.repo.FindByID(ctx, groupID)
		},
		inScope: func(cg *domain.Cardgroup) bool {
			return cg.IsOwnedBy(ownerID)
		},
		newCursor: func(id string) *repository.CardgroupCursor {
			return &repository.CardgroupCursor{ID: id}
		},
		applyKey: applyCardgroupOrderKey,
		fromRow: func(c *repository.CardgroupCursor, cg *domain.Cardgroup) {
			value := cg.UpdatedAt
			c.UpdatedAt = &value
		},
		infraWrap: "usecase: cardgroup: hydrate cursor",
	})
}
