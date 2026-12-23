package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/textdic"
	"backend/internal/usecase/ucerr"
)

type MasterCardUsecase interface {
	ListMasterCards(ctx context.Context, in MasterCardConnectionInput) (*Connection[*domain.MasterCard], error)
	ListPublicMasterCards(ctx context.Context, in MasterCardConnectionInput) (*Connection[*domain.MasterCard], error)
	CreateMasterCard(ctx context.Context, in CreateMasterCardInput) (CreateMasterCardOutcome, error)
	UpdateMasterCard(ctx context.Context, id string, in UpdateMasterCardInput) (UpdateMasterCardOutcome, error)
	DeleteMasterCard(ctx context.Context, id string) error
	DeleteMasterCards(ctx context.Context, ids []string) (int64, error)
	ImportMasterCards(ctx context.Context, in ImportMasterCardsInput) (ImportMasterCardsOutput, error)
}

var masterCardOrdering = cursorOrderingOf(repository.MasterCardPageOrder)

type MasterCardConnectionInput struct {
	MasterCardgroupID string
	First             *int
	After             *string
	Search            *string
}

type masterCardRepoForMasterCard interface {
	Create(ctx context.Context, c *domain.MasterCard) error
	FindByMasterCardgroupAndFront(ctx context.Context, masterCardgroupID, front string) (*domain.MasterCard, error)
	Update(ctx context.Context, id string, patch repository.MasterCardUpdate) (*domain.MasterCard, error)
	Delete(ctx context.Context, id string) error
	DeleteMany(ctx context.Context, ids []string) (int64, error)
	UpsertManyTx(ctx context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error)
	FindPageByMasterCardgroup(
		ctx context.Context,
		masterCardgroupID string,
		after *repository.MasterCardCursor,
		first int,
		search *string,
	) ([]*domain.MasterCard, error)
	CountByMasterCardgroup(ctx context.Context, masterCardgroupID string, search *string) (int64, error)
	FindByID(ctx context.Context, id string) (*domain.MasterCard, error)
}

type masterCardgroupRepoForMasterCard = publishedMasterFinder

type masterCardUsecase struct {
	clock             Clock
	masterCardRepo    masterCardRepoForMasterCard
	gate              publishedMasterGate
	adminGate         *AdminGate
	tx                repository.TxRunner
	processCardImport func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error)
	logger            *slog.Logger
}

// A nil transaction runner in production would make GORM panic during import.
func NewMasterCardUsecase(
	tx repository.TxRunner,
	masterCard masterCardRepoForMasterCard,
	masterCardgroup masterCardgroupRepoForMasterCard,
	adminGate *AdminGate,
	logger *slog.Logger,
) MasterCardUsecase {
	if masterCard == nil {
		panic("usecase: master card: masterCard repository is required")
	}
	if masterCardgroup == nil {
		panic("usecase: master card: masterCardgroup repository is required")
	}
	if adminGate == nil {
		panic("usecase: master card: adminGate is required")
	}
	if logger == nil {
		panic("usecase: master card: logger is required")
	}
	return &masterCardUsecase{
		tx:                tx,
		clock:             systemClock{},
		masterCardRepo:    masterCard,
		gate:              newPublishedMasterGate(masterCardgroup),
		adminGate:         adminGate,
		processCardImport: textdic.Process,
		logger:            logger,
	}
}

type CreateMasterCardInput struct {
	MasterCardgroupID string
	Front             string
	Back              string
}

type CreateMasterCardOutcome struct {
	Card      *domain.MasterCard
	Duplicate *DuplicateCardInfo
}

type UpdateMasterCardInput struct {
	Front *string
	Back  *string
}

type UpdateMasterCardOutcome struct {
	Card       *domain.MasterCard
	Validation *InputValidationInfo
}

type ImportMasterCardsInput struct {
	MasterCardgroupID string
	Payload           string
}

type ImportMasterCardsOutput struct {
	Inserted int64
	Updated  int64
	Errors   []CardImportError
}

// PostgreSQL compares master_cards.front case-insensitively because it uses citext.
func (u *masterCardUsecase) CreateMasterCard(ctx context.Context, in CreateMasterCardInput) (CreateMasterCardOutcome, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: master card: create"); err != nil {
		return CreateMasterCardOutcome{}, err
	}
	if in.MasterCardgroupID == "" {
		return CreateMasterCardOutcome{}, ucerr.NewValidationError("masterCardgroupId", "masterCardgroupId is required")
	}
	now := u.clock.Now().UTC()
	card, err := domain.NewMasterCard(in.MasterCardgroupID, in.Front, in.Back, 0, now)
	if err != nil {
		return CreateMasterCardOutcome{}, translateCardErr(err)
	}
	if err := u.masterCardRepo.Create(ctx, card); err != nil {
		if errors.Is(err, repository.ErrCardDuplicateFront) {
			dup, recoverErr := recoverDuplicateFront(func() (string, string, error) {
				existing, lookupErr := u.masterCardRepo.FindByMasterCardgroupAndFront(ctx, in.MasterCardgroupID, string(card.Front))
				if lookupErr != nil {
					return "", "", lookupErr
				}
				return existing.ID, string(existing.Back), nil
			}, "usecase: master card: lookup duplicate after 23505")
			if recoverErr != nil {
				return CreateMasterCardOutcome{}, recoverErr
			}
			return CreateMasterCardOutcome{Duplicate: dup}, nil
		}
		if errors.Is(err, repository.ErrMasterCardgroupNotFound) {
			return CreateMasterCardOutcome{}, ucerr.NewValidationError("masterCardgroupId", "master cardgroup not found")
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			return CreateMasterCardOutcome{}, translated
		}
		return CreateMasterCardOutcome{}, wrapInfraErr(err, "usecase: master card: create: repo create")
	}
	return CreateMasterCardOutcome{Card: card}, nil
}

func (u *masterCardUsecase) UpdateMasterCard(ctx context.Context, id string, in UpdateMasterCardInput) (UpdateMasterCardOutcome, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: master card: update"); err != nil {
		return UpdateMasterCardOutcome{}, err
	}

	// A temporary card avoids an extra repository read.
	frontPatch, backPatch, info, err := stageCardFacePatch(&domain.MasterCard{}, in.Front, in.Back, "usecase: master card")
	if err != nil {
		return UpdateMasterCardOutcome{}, err
	}
	if info != nil {
		return UpdateMasterCardOutcome{Validation: info}, nil
	}
	patch := repository.MasterCardUpdate{Front: frontPatch, Back: backPatch}
	updated, err := u.masterCardRepo.Update(ctx, id, patch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return UpdateMasterCardOutcome{}, ucerr.NewValidationError("id", "master card not found")
		}
		return UpdateMasterCardOutcome{}, mapCardFaceUpdateErr(err, "usecase: master card: update: repo update")
	}
	return UpdateMasterCardOutcome{Card: updated}, nil
}

func (u *masterCardUsecase) DeleteMasterCard(ctx context.Context, id string) error {
	if _, err := u.adminGate.Require(ctx, "usecase: master card: delete"); err != nil {
		return err
	}
	if err := u.masterCardRepo.Delete(ctx, id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ucerr.NewValidationError("id", "master card not found")
		}
		return wrapInfraErr(err, "usecase: master card: delete: repo delete")
	}
	return nil
}

func (u *masterCardUsecase) DeleteMasterCards(ctx context.Context, ids []string) (int64, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: master card: bulk delete"); err != nil {
		return 0, err
	}
	if err := checkBulkDeleteCap(ids); err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	valid := filterParseableIDs(ids)
	if len(valid) == 0 {
		return 0, nil
	}
	n, err := u.masterCardRepo.DeleteMany(ctx, valid)
	if err != nil {
		return 0, wrapInfraErr(err, "usecase: master card: bulk delete: repo delete many")
	}
	if n < int64(len(ids)) {
		u.logger.LogAttrs(ctx, slog.LevelInfo, "master card bulk delete: partial match",
			slog.Int("requested", len(ids)),
			slog.Int64("deleted", n),
		)
	}
	return n, nil
}

func (u *masterCardUsecase) ImportMasterCards(ctx context.Context, in ImportMasterCardsInput) (ImportMasterCardsOutput, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: master card: import"); err != nil {
		return ImportMasterCardsOutput{}, err
	}

	if in.MasterCardgroupID == "" {
		return ImportMasterCardsOutput{}, ucerr.NewValidationError("masterCardgroupId", "masterCardgroupId is required")
	}
	// Master decks have no owner, so admin authorization suffices for every deck.

	res, err := runCardImport(ctx, in.Payload, cardImportPipeline[*domain.MasterCard]{
		now:     u.clock.Now().UTC(),
		wrap:    "usecase: master card: import",
		process: u.processCardImport,
		// PostgreSQL raises 21000 if one upsert targets the same citext key twice.
		dedupeKey: masterFrontKey,
		newRow: func(front, back domain.CardText, now time.Time) (*domain.MasterCard, error) {
			return domain.NewMasterCardFromValidated(in.MasterCardgroupID, front, back, 0, now)
		},
		tx: u.tx,
		upsert: func(ctx context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error) {
			return u.masterCardRepo.UpsertManyTx(ctx, tx, cards)
		},
		translateTxErr: translateMasterCardgroupNotFound,
	})
	if err != nil {
		return ImportMasterCardsOutput{}, err
	}
	return ImportMasterCardsOutput(res), nil
}

func (u *masterCardUsecase) ListMasterCards(
	ctx context.Context, in MasterCardConnectionInput,
) (*Connection[*domain.MasterCard], error) {
	return u.listMasterCardsCore(ctx, in, "usecase: master card: list", func(ctx context.Context) error {
		_, err := u.adminGate.Require(ctx, "usecase: master card: list")
		return err
	})
}

func (u *masterCardUsecase) ListPublicMasterCards(
	ctx context.Context, in MasterCardConnectionInput,
) (*Connection[*domain.MasterCard], error) {
	return u.listMasterCardsCore(ctx, in, "usecase: master card: public list", func(ctx context.Context) error {
		if err := requireCallerSub(auth.UserFrom(ctx)); err != nil {
			return err
		}
		_, missing, err := u.gate.verify(ctx, in.MasterCardgroupID, "usecase: master card: public list: find published by id")
		// Public callers must not be able to distinguish draft or empty decks from unknown decks.
		if missing {
			return ucerr.NewValidationError("masterCardgroupId", "master deck not found")
		}
		return err
	})
}

func (u *masterCardUsecase) listMasterCardsCore(
	ctx context.Context, in MasterCardConnectionInput, opPrefix string, authorize func(context.Context) error,
) (*Connection[*domain.MasterCard], error) {
	if err := authorize(ctx); err != nil {
		return nil, err
	}

	first, err := resolveRelayPage(in.First, in.After, resolveStandardPageSize)
	if err != nil {
		return nil, err
	}

	after, err := u.resolveMasterCardCursor(ctx, in.After, in.MasterCardgroupID, "after")
	if err != nil {
		return nil, err
	}

	// The repository assumes any non-nil search term is trimmed and nonempty.
	search := normalizeSearch(in.Search)

	return buildConnection(first, after != nil, connectionSpec[*domain.MasterCard]{
		ordering: masterCardOrdering,
		id:       func(c *domain.MasterCard) string { return c.ID },
		orderKey: func(card *domain.MasterCard) (id, key string, ok bool) {
			if card == nil {
				return "", "", false
			}
			return card.ID, masterCardOrderKey(card), true
		},
	}, func(want int) ([]*domain.MasterCard, error) {
		rows, e := u.masterCardRepo.FindPageByMasterCardgroup(
			ctx, in.MasterCardgroupID, after, want, search,
		)
		if e != nil {
			return nil, wrapInfraErr(e, opPrefix+": find page")
		}
		return rows, nil
	}, func(ctx context.Context) (int64, error) {
		total, err := u.masterCardRepo.CountByMasterCardgroup(ctx, in.MasterCardgroupID, search)
		if err != nil {
			return 0, wrapInfraErr(err, opPrefix+": count")
		}
		return total, nil
	})
}

func masterCardOrderKey(card *domain.MasterCard) string {
	return strconv.Itoa(card.Position)
}

func applyMasterCardOrderKey(c *repository.MasterCardCursor, key string) error {
	n, err := decodeIntOrderKey(key)
	if err != nil {
		return err
	}
	c.Position = &n
	return nil
}

// Reading the current position after a reorder can skip or repeat cards.
// The fallback supports cursors saved by older clients.
// Even a self-contained v2 cursor must stay within the requested deck.
func (u *masterCardUsecase) resolveMasterCardCursor(
	ctx context.Context,
	cursorStr *string,
	masterCardgroupID string,
	field string,
) (*repository.MasterCardCursor, error) {
	return resolveHydratedCursor(ctx, cursorStr, field, cursorHydration[*domain.MasterCard, repository.MasterCardCursor]{
		ordering: masterCardOrdering,
		find:     u.masterCardRepo.FindByID,
		inScope: func(card *domain.MasterCard) bool {
			return card.BelongsToMasterCardgroup(masterCardgroupID)
		},
		newCursor: func(id string) *repository.MasterCardCursor {
			return &repository.MasterCardCursor{ID: id}
		},
		applyKey: applyMasterCardOrderKey,
		fromRow: func(c *repository.MasterCardCursor, card *domain.MasterCard) {
			value := card.Position
			c.Position = &value
		},
		infraWrap: "usecase: master card: resolve cursor: find by id",
	})
}
