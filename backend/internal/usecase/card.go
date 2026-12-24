package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type CardRepository interface {
	FindByID(ctx context.Context, id domain.CardID) (*domain.Card, error)
	FindPageByCardgroup(ctx context.Context, cardgroupID domain.CardgroupID, after *repository.CardCursor, first int, search *string) ([]*domain.Card, error)
	CountByCardgroup(ctx context.Context, cardgroupID domain.CardgroupID, search *string) (int64, error)
	Create(ctx context.Context, card *domain.Card) error
	FindByCardgroupAndFront(ctx context.Context, cardgroupID domain.CardgroupID, front string) (*domain.Card, error)
	Update(ctx context.Context, id domain.CardID, patch repository.CardUpdate) (*domain.Card, error)
	Delete(ctx context.Context, id domain.CardID) error
	DeleteByIDs(ctx context.Context, ownerID domain.UserID, ids []domain.CardID) (int64, error)
}

type CardgroupRepositoryForCard interface {
	FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error)
}

type CardUsecase interface {
	Create(ctx context.Context, in CreateCardInput) (CreateCardOutcome, error)
	Update(ctx context.Context, id string, in UpdateCardInput) (UpdateCardOutcome, error)
	Delete(ctx context.Context, id string) error
	ListCardsByCardgroupConnection(ctx context.Context, in CardConnectionInput) (*Connection[*domain.Card], error)
	BulkDelete(ctx context.Context, ids []string) (int64, error)
}

type cardUsecase struct {
	clock         Clock
	cardRepo      CardRepository
	cardgroupRepo CardgroupRepositoryForCard
	logger        *slog.Logger
}

func NewCardUsecase(
	cardRepo CardRepository,
	cardgroupRepo CardgroupRepositoryForCard,
	logger *slog.Logger,
) CardUsecase {
	if logger == nil {
		panic("usecase: card: logger is required")
	}
	return &cardUsecase{
		clock:         systemClock{},
		cardRepo:      cardRepo,
		cardgroupRepo: cardgroupRepo,
		logger:        logger,
	}
}

type CreateCardInput struct {
	CardgroupID string
	Front       string
	Back        string
}

type CreateCardOutcome struct {
	Card      *domain.Card
	Duplicate *DuplicateCardInfo
}

type DuplicateCardInfo struct {
	ExistingID   string
	ExistingBack string
}

type UpdateCardInput struct {
	Front *string
	Back  *string
}

type UpdateCardOutcome struct {
	Card       *domain.Card
	Validation *InputValidationInfo
}

var cardOrdering = cursorOrderingOf(repository.CardBatchOrder)

type CardConnectionInput struct {
	CardgroupID string
	First       *int
	After       *PageCursor
	Search      *string
}

const (
	defaultPageSize = 20
	maxPageSize     = 100
	maxBulkDelete   = 100
)

func (u *cardUsecase) Create(ctx context.Context, in CreateCardInput) (CreateCardOutcome, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return CreateCardOutcome{}, err
	}
	cardgroupID, err := authorizeCardgroupInput(ctx, u.cardgroupRepo, in.CardgroupID, domain.UserID(user.Sub))
	if err != nil {
		return CreateCardOutcome{}, err
	}

	now := u.clock.Now().UTC()
	card, err := domain.NewCard(cardgroupID, in.Front, in.Back, 0, now)
	if err != nil {
		return CreateCardOutcome{}, translateCardErr(err)
	}
	if err := u.cardRepo.Create(ctx, card); err != nil {
		if errors.Is(err, repository.ErrCardDuplicateFront) {
			dup, recoverErr := recoverDuplicateFront(func() (string, string, error) {
				existing, lookupErr := u.cardRepo.FindByCardgroupAndFront(ctx, cardgroupID, string(card.Front))
				if lookupErr != nil {
					return "", "", lookupErr
				}
				return string(existing.ID), string(existing.Back), nil
			}, "usecase: card: lookup duplicate after 23505")
			if recoverErr != nil {
				return CreateCardOutcome{}, recoverErr
			}
			return CreateCardOutcome{Duplicate: dup}, nil
		}
		// A concurrent cardgroup deletion after authorization can cause a foreign key violation on insert.
		if translated := translateCardCardgroupNotFound(err); translated != nil {
			return CreateCardOutcome{}, translated
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			return CreateCardOutcome{}, translated
		}
		return CreateCardOutcome{}, wrapInfraErr(err, "usecase: card: create: repo create")
	}
	return CreateCardOutcome{Card: card}, nil
}

func (u *cardUsecase) findOwnedCard(ctx context.Context, id domain.CardID, userID domain.UserID, operation string) (*domain.Card, error) {
	card, err := u.cardRepo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, cardNotFound("id")
		}
		return nil, wrapInfraErr(err, operation+": find by id")
	}
	if err := authorizeOwnedCardgroup(ctx, u.cardgroupRepo, card.CardgroupID, userID, cardNotFound("id")); err != nil {
		return nil, err
	}
	return card, nil
}

func (u *cardUsecase) Update(ctx context.Context, id string, in UpdateCardInput) (UpdateCardOutcome, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return UpdateCardOutcome{}, err
	}
	cardID, ok := domain.ParseID[domain.CardID](id)
	if !ok {
		info, err := liftValidationErr(cardNotFound("id"))
		return UpdateCardOutcome{Validation: info}, err
	}
	existing, err := u.findOwnedCard(ctx, cardID, domain.UserID(user.Sub), "usecase: card: update")
	if err != nil {
		info, err := liftValidationErr(err)
		return UpdateCardOutcome{Validation: info}, err
	}

	frontPatch, backPatch, info, err := stageCardFacePatch(existing, in.Front, in.Back, "usecase: card")
	if err != nil {
		return UpdateCardOutcome{}, err
	}
	if info != nil {
		return UpdateCardOutcome{Validation: info}, nil
	}
	patch := repository.CardUpdate{Front: frontPatch, Back: backPatch}
	updated, err := u.cardRepo.Update(ctx, cardID, patch)
	if err != nil {
		return UpdateCardOutcome{}, mapCardFaceUpdateErr(err, "usecase: card: update: repo update")
	}
	return UpdateCardOutcome{Card: updated}, nil
}

func (u *cardUsecase) Delete(ctx context.Context, id string) error {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return err
	}
	cardID, ok := domain.ParseID[domain.CardID](id)
	if !ok {
		return cardNotFound("id")
	}
	if _, err := u.findOwnedCard(ctx, cardID, domain.UserID(user.Sub), "usecase: card: delete"); err != nil {
		return err
	}
	if err := u.cardRepo.Delete(ctx, cardID); err != nil {
		return wrapInfraErr(err, "usecase: card: delete: repo delete")
	}
	return nil
}

func (u *cardUsecase) ListCardsByCardgroupConnection(
	ctx context.Context, in CardConnectionInput,
) (*Connection[*domain.Card], error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return nil, err
	}
	cardgroupID, err := authorizeCardgroupInput(ctx, u.cardgroupRepo, in.CardgroupID, domain.UserID(user.Sub))
	if err != nil {
		return nil, err
	}

	first, err := resolveRelayPage(in.First, in.After, resolveStandardPageSize)
	if err != nil {
		return nil, err
	}

	ordering := cardOrdering

	after, err := u.resolveCardCursor(in.After, ordering, "after")
	if err != nil {
		return nil, err
	}

	search := normalizeSearch(in.Search)

	return buildConnection(first, after != nil, connectionSpec[*domain.Card]{
		ordering: ordering,
		id:       func(c *domain.Card) string { return string(c.ID) },
		orderKey: func(c *domain.Card) (string, string, bool) { return string(c.ID), cardOrderKey(c), true },
	}, func(want int) ([]*domain.Card, error) {
		rows, e := u.cardRepo.FindPageByCardgroup(
			ctx, cardgroupID, after, want, search,
		)
		if e != nil {
			return nil, wrapInfraErr(e, "usecase: card: list by cardgroup: find page")
		}
		return rows, nil
	}, func(ctx context.Context) (int64, error) {
		total, err := u.cardRepo.CountByCardgroup(ctx, cardgroupID, search)
		if err != nil {
			return 0, wrapInfraErr(err, "usecase: card: list by cardgroup: count")
		}
		return total, nil
	})
}

func cardOrderKey(c *domain.Card) string {
	return encodeTimeOrderKey(c.CreatedAt) + "," + strconv.Itoa(c.Position)
}

func applyCardOrderKey(c *repository.CardCursor, key string) error {
	i := strings.LastIndexByte(key, ',')
	if i < 0 {
		return errCursorKeyMalformed
	}
	createdAt, err := decodeTimeOrderKey(key[:i])
	if err != nil {
		return err
	}
	position, err := decodeIntOrderKey(key[i+1:])
	if err != nil {
		return err
	}
	c.CreatedAt, c.Position = createdAt, position
	return nil
}

// The cursor carries its own keys, so paging survives deletion of the boundary card; the page query scopes it to the authorized cardgroup.
func (u *cardUsecase) resolveCardCursor(after *PageCursor, ordering PageOrdering, field string) (*repository.CardCursor, error) {
	p, present, err := requirePageCursor(after, field)
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, nil
	}
	if !p.HasOrdering || p.Ordering != ordering {
		return nil, ucerr.NewValidationError(field, "cursor does not match the requested ordering")
	}
	c := &repository.CardCursor{ID: p.ID}
	if err := applyCardOrderKey(c, p.OrderKey); err != nil {
		return nil, ucerr.NewValidationError(field, "invalid cursor")
	}
	return c, nil
}

// The SQL subquery is the only ownership check for bulk deletes.
func (u *cardUsecase) BulkDelete(ctx context.Context, ids []string) (int64, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return 0, err
	}
	return bulkDeleteCards(ids, func(valid []domain.CardID) (int64, error) {
		deleted, err := u.cardRepo.DeleteByIDs(ctx, domain.UserID(user.Sub), valid)
		if err != nil {
			return 0, wrapInfraErr(err, "usecase: card: bulk delete")
		}
		return deleted, nil
	}, func(requested int, deleted int64) {
		u.logger.LogAttrs(ctx, slog.LevelInfo, "bulk delete: partial match",
			slog.String("user_id", user.Sub),
			slog.Int("requested", requested),
			slog.Int64("deleted", deleted),
		)
	})
}
