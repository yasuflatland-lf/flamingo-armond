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
	After             *PageCursor
	Search            *string
}

type masterCardRepoForMasterCard interface {
	CreateTx(ctx context.Context, tx repository.Tx, c *domain.MasterCard) error
	FindByMasterCardgroupAndFront(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, front string) (*domain.MasterCard, error)
	UpdateTx(ctx context.Context, tx repository.Tx, id domain.MasterCardID, patch repository.MasterCardUpdate) (*domain.MasterCard, error)
	DeleteTx(ctx context.Context, tx repository.Tx, id domain.MasterCardID) error
	DeleteManyTx(ctx context.Context, tx repository.Tx, ids []domain.MasterCardID) (int64, error)
	UpsertManyKeepPositionTx(ctx context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error)
	FindPageByMasterCardgroup(
		ctx context.Context,
		masterCardgroupID domain.MasterCardgroupID,
		after *repository.MasterCardCursor,
		first int,
		search *string,
	) ([]*domain.MasterCard, error)
	CountByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, search *string) (int64, error)
	FindByID(ctx context.Context, id domain.MasterCardID) (*domain.MasterCard, error)
}

type masterCardgroupRepoForMasterCard = publishedMasterFinder

type masterCardUsecase struct {
	clock             Clock
	masterCardRepo    masterCardRepoForMasterCard
	gate              publishedMasterGate
	adminGate         *AdminGate
	tx                repository.TxRunner
	processCardImport func(string) ([]textdic.ParsedWord, []textdic.ValidationError)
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
	Payload           ImportText
}

type ImportMasterCardsOutput struct {
	Inserted int64
	Updated  int64
	Errors   []CardImportError
}

// PostgreSQL compares master_cards.front case-insensitively because it uses citext.
func (u *masterCardUsecase) CreateMasterCard(ctx context.Context, in CreateMasterCardInput) (CreateMasterCardOutcome, error) {
	const prefix = "usecase: master card: create"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return CreateMasterCardOutcome{}, err
	}
	if in.MasterCardgroupID == "" {
		return CreateMasterCardOutcome{}, ucerr.NewValidationError("masterCardgroupId", "masterCardgroupId is required")
	}
	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](in.MasterCardgroupID)
	if !ok {
		return CreateMasterCardOutcome{}, translateMasterCardgroupNotFound(repository.ErrMasterCardgroupNotFound)
	}
	now := u.clock.Now().UTC()
	card, err := domain.NewMasterCard(masterCardgroupID, in.Front, in.Back, 0, now)
	if err != nil {
		return CreateMasterCardOutcome{}, translateCardErr(err)
	}

	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		repoErr = u.masterCardRepo.CreateTx(ctx, tx, card)
		return repoErr
	})
	if err != nil {
		if isMasterWritePassthrough(err) {
			return CreateMasterCardOutcome{}, err
		}
		if repoErr == nil {
			return CreateMasterCardOutcome{}, wrapInfraErr(err, prefix+": tx")
		}
		if errors.Is(repoErr, repository.ErrCardDuplicateFront) {
			dup, recoverErr := recoverDuplicateFront(func() (string, string, error) {
				existing, lookupErr := u.masterCardRepo.FindByMasterCardgroupAndFront(ctx, card.MasterCardgroupID, string(card.Front))
				if lookupErr != nil {
					return "", "", lookupErr
				}
				return string(existing.ID), string(existing.Back), nil
			}, "usecase: master card: lookup duplicate after 23505")
			if recoverErr != nil {
				return CreateMasterCardOutcome{}, recoverErr
			}
			return CreateMasterCardOutcome{Duplicate: dup}, nil
		}
		if translated := translateMasterCardgroupNotFound(repoErr); translated != nil {
			return CreateMasterCardOutcome{}, translated
		}
		if translated := translateTextLengthViolation(repoErr); translated != nil {
			return CreateMasterCardOutcome{}, translated
		}
		return CreateMasterCardOutcome{}, wrapInfraErr(repoErr, prefix+": repo create")
	}
	return CreateMasterCardOutcome{Card: card}, nil
}

func masterCardNotFoundInput() error {
	return ucerr.NewValidationError("id", "master card not found")
}

func (u *masterCardUsecase) UpdateMasterCard(ctx context.Context, id string, in UpdateMasterCardInput) (UpdateMasterCardOutcome, error) {
	const prefix = "usecase: master card: update"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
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
	cardID, ok := domain.ParseID[domain.MasterCardID](id)
	if !ok {
		return UpdateMasterCardOutcome{}, masterCardNotFoundInput()
	}
	patch := repository.MasterCardUpdate{Front: frontPatch, Back: backPatch}
	var updated *domain.MasterCard
	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		updated, repoErr = u.masterCardRepo.UpdateTx(ctx, tx, cardID, patch)
		return repoErr
	})
	if err != nil {
		if isMasterWritePassthrough(err) {
			return UpdateMasterCardOutcome{}, err
		}
		if repoErr == nil {
			return UpdateMasterCardOutcome{}, wrapInfraErr(err, prefix+": tx")
		}
		if errors.Is(repoErr, repository.ErrNotFound) {
			return UpdateMasterCardOutcome{}, masterCardNotFoundInput()
		}
		return UpdateMasterCardOutcome{}, mapCardFaceUpdateErr(repoErr, prefix+": repo update")
	}
	return UpdateMasterCardOutcome{Card: updated}, nil
}

func (u *masterCardUsecase) DeleteMasterCard(ctx context.Context, id string) error {
	const prefix = "usecase: master card: delete"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return err
	}

	cardID, ok := domain.ParseID[domain.MasterCardID](id)
	if !ok {
		return masterCardNotFoundInput()
	}
	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		repoErr = u.masterCardRepo.DeleteTx(ctx, tx, cardID)
		return repoErr
	})
	if err != nil {
		if isMasterWritePassthrough(err) {
			return err
		}
		if repoErr == nil {
			return wrapInfraErr(err, prefix+": tx")
		}
		if errors.Is(repoErr, repository.ErrNotFound) {
			return masterCardNotFoundInput()
		}
		return wrapInfraErr(repoErr, prefix+": repo delete")
	}
	return nil
}

func (u *masterCardUsecase) DeleteMasterCards(ctx context.Context, ids []string) (int64, error) {
	const prefix = "usecase: master card: bulk delete"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return 0, err
	}
	return bulkDeleteCards(ids, func(valid []domain.MasterCardID) (int64, error) {
		var deleted int64
		var repoErr error
		err := u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
			deleted, repoErr = u.masterCardRepo.DeleteManyTx(ctx, tx, valid)
			return repoErr
		})
		if err != nil {
			if isMasterWritePassthrough(err) {
				return 0, err
			}
			if repoErr == nil {
				return 0, wrapInfraErr(err, prefix+": tx")
			}
			return 0, wrapInfraErr(repoErr, prefix+": repo delete many")
		}
		return deleted, nil
	}, func(requested int, deleted int64) {
		u.logger.LogAttrs(ctx, slog.LevelInfo, "master card bulk delete: partial match",
			slog.Int("requested", requested),
			slog.Int64("deleted", deleted),
		)
	})
}

func (u *masterCardUsecase) ImportMasterCards(ctx context.Context, in ImportMasterCardsInput) (ImportMasterCardsOutput, error) {
	const prefix = "usecase: master card: import"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return ImportMasterCardsOutput{}, err
	}

	if in.MasterCardgroupID == "" {
		return ImportMasterCardsOutput{}, ucerr.NewValidationError("masterCardgroupId", "masterCardgroupId is required")
	}
	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](in.MasterCardgroupID)
	if !ok {
		return ImportMasterCardsOutput{}, translateMasterCardgroupNotFound(repository.ErrMasterCardgroupNotFound)
	}
	// Master decks have no owner, so admin authorization suffices for every deck.

	res, err := runCardImport(ctx, in.Payload, cardImportPipeline[*domain.MasterCard]{
		now:     u.clock.Now().UTC(),
		wrap:    prefix,
		process: u.processCardImport,
		// PostgreSQL raises 21000 if one upsert targets the same citext key twice.
		dedupeKey: masterFrontKey,
		newRow: func(front, back domain.CardText, now time.Time) (*domain.MasterCard, error) {
			return domain.NewMasterCardFromValidated(masterCardgroupID, front, back, 0, now)
		},
		tx: func(ctx context.Context, fn func(repository.Tx) error) error {
			return u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, fn)
		},
		upsert: func(ctx context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error) {
			return u.masterCardRepo.UpsertManyKeepPositionTx(ctx, tx, cards)
		},
		translateTxErr: func(err error) error {
			if forbidden, ok := errors.AsType[*ucerr.ForbiddenError](err); ok {
				return forbidden
			}
			return translateMasterCardgroupNotFound(err)
		},
	})
	if err != nil {
		return ImportMasterCardsOutput{}, err
	}
	return ImportMasterCardsOutput(res), nil
}

func (u *masterCardUsecase) ListMasterCards(
	ctx context.Context, in MasterCardConnectionInput,
) (*Connection[*domain.MasterCard], error) {
	return u.listMasterCardsCore(ctx, in, "usecase: master card: list", func(ctx context.Context) (domain.MasterCardgroupID, error) {
		if _, err := u.adminGate.Require(ctx, "usecase: master card: list"); err != nil {
			return "", err
		}
		id, ok := domain.ParseID[domain.MasterCardgroupID](in.MasterCardgroupID)
		if !ok {
			return "", ucerr.NewValidationError("masterCardgroupId", "master deck not found")
		}
		return id, nil
	})
}

func (u *masterCardUsecase) ListPublicMasterCards(
	ctx context.Context, in MasterCardConnectionInput,
) (*Connection[*domain.MasterCard], error) {
	return u.listMasterCardsCore(ctx, in, "usecase: master card: public list", func(ctx context.Context) (domain.MasterCardgroupID, error) {
		if err := requireCallerSub(auth.UserFrom(ctx)); err != nil {
			return "", err
		}
		deck, missing, err := u.gate.verify(ctx, in.MasterCardgroupID, "usecase: master card: public list: find published by id")
		if err != nil {
			return "", err
		}
		// Public callers must not be able to distinguish draft or empty decks from unknown decks.
		if missing {
			return "", ucerr.NewValidationError("masterCardgroupId", "master deck not found")
		}
		return deck.ID, nil
	})
}

func (u *masterCardUsecase) listMasterCardsCore(
	ctx context.Context, in MasterCardConnectionInput, opPrefix string,
	authorize func(context.Context) (domain.MasterCardgroupID, error),
) (*Connection[*domain.MasterCard], error) {
	masterCardgroupID, err := authorize(ctx)
	if err != nil {
		return nil, err
	}

	first, err := resolveRelayPage(in.First, in.After, resolveStandardPageSize)
	if err != nil {
		return nil, err
	}

	after, err := u.resolveMasterCardCursor(ctx, in.After, masterCardgroupID, "after")
	if err != nil {
		return nil, err
	}

	// The repository assumes any non-nil search term is trimmed and nonempty.
	search := normalizeSearch(in.Search)

	return buildConnection(first, after != nil, connectionSpec[*domain.MasterCard]{
		ordering: masterCardOrdering,
		id:       func(c *domain.MasterCard) string { return string(c.ID) },
		orderKey: func(card *domain.MasterCard) (id, key string, ok bool) {
			if card == nil {
				return "", "", false
			}
			return string(card.ID), masterCardOrderKey(card), true
		},
	}, func(want int) ([]*domain.MasterCard, error) {
		rows, e := u.masterCardRepo.FindPageByMasterCardgroup(
			ctx, masterCardgroupID, after, want, search,
		)
		if e != nil {
			return nil, wrapInfraErr(e, opPrefix+": find page")
		}
		return rows, nil
	}, func(ctx context.Context) (int64, error) {
		total, err := u.masterCardRepo.CountByMasterCardgroup(ctx, masterCardgroupID, search)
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
	after *PageCursor,
	masterCardgroupID domain.MasterCardgroupID,
	field string,
) (*repository.MasterCardCursor, error) {
	return resolveHydratedCursor(ctx, after, field, cursorHydration[*domain.MasterCard, repository.MasterCardCursor]{
		ordering: masterCardOrdering,
		find: func(ctx context.Context, cursorID string) (*domain.MasterCard, error) {
			return u.masterCardRepo.FindByID(ctx, domain.MasterCardID(cursorID))
		},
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
