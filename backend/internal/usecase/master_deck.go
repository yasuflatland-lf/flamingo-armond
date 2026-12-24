package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// A deck can be unpublished after the catalog check. FOR SHARE blocks unpublishing during writes.
type masterDeckCardgroupRepo interface {
	FindPublishedByID(ctx context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	FindPublishedByIDTx(ctx context.Context, tx repository.Tx, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	ListPublishedDefaultStartersTx(ctx context.Context, tx repository.Tx) ([]*domain.MasterCardgroup, error)
}

// A second pooled connection per transaction can exhaust the pool under concurrent writes.
type masterDeckCardRepo interface {
	ListByMasterCardgroupTx(ctx context.Context, tx repository.Tx, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error)
	ListByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error)
}

type masterDeckUserCardRepo interface {
	UpsertManyTx(ctx context.Context, tx repository.Tx, cards []*domain.Card) (repository.UpsertManyTxResult, error)
	FoldFrontCaseToTx(ctx context.Context, tx repository.Tx, cardgroupID string, fronts []string) (int64, error)
	CountMatchingFrontsFold(ctx context.Context, cardgroupID string, loweredFronts []string) (int64, error)
}

type masterDeckUserCardgroupRepo interface {
	cardgroupAdmissionRepo
	FindByID(ctx context.Context, id string) (*domain.Cardgroup, error)
	CreateTx(ctx context.Context, tx repository.Tx, cg *domain.Cardgroup) error
}

type SeedForNewUserUsecase interface {
	SeedForNewUser(ctx context.Context, userID domain.UserID) ([]*domain.Cardgroup, error)
}

type CopyMasterToUserUsecase interface {
	CopyMasterToUser(ctx context.Context, masterID domain.MasterCardgroupID, ownerID domain.UserID) (CopyMasterToUserResult, error)
}

type CopyMasterToUserResult struct {
	Cardgroup    *domain.Cardgroup
	LimitReached *CardgroupLimitInfo
}

type MergeMasterResult struct {
	Cardgroup *domain.Cardgroup
	Added     int64
	Updated   int64
}

type MergeMasterIntoCardgroupUsecase interface {
	MergeMasterIntoCardgroup(ctx context.Context, masterID domain.MasterCardgroupID, destCardgroupID domain.CardgroupID, ownerID domain.UserID) (*MergeMasterResult, error)
}

type PreviewMergeResult struct {
	Added   int64
	Updated int64
}

type PreviewMergeMasterIntoCardgroupUsecase interface {
	PreviewMergeMasterIntoCardgroup(ctx context.Context, masterID domain.MasterCardgroupID, destCardgroupID domain.CardgroupID, ownerID domain.UserID) (PreviewMergeResult, error)
}

type masterDeckUsecase struct {
	clock      Clock
	masterCG   masterDeckCardgroupRepo
	masterCard masterDeckCardRepo
	userCard   masterDeckUserCardRepo
	userCG     masterDeckUserCardgroupRepo
	roles      AdminRoleTxReader
	tx         repository.TxRunner
	logger     *slog.Logger
}

func NewMasterDeckUsecase(
	masterCG masterDeckCardgroupRepo,
	masterCard masterDeckCardRepo,
	userCard masterDeckUserCardRepo,
	userCG masterDeckUserCardgroupRepo,
	roles AdminRoleTxReader,
	tx repository.TxRunner,
	logger *slog.Logger,
) *masterDeckUsecase {
	if masterCG == nil {
		panic("usecase: master deck: masterCG is required")
	}
	if masterCard == nil {
		panic("usecase: master deck: masterCard is required")
	}
	if userCard == nil {
		panic("usecase: master deck: userCard is required")
	}
	if userCG == nil {
		panic("usecase: master deck: userCG is required")
	}
	if roles == nil {
		panic("usecase: master deck: admin role reader is required")
	}
	if tx == nil {
		panic("usecase: master deck: tx runner is required")
	}
	if logger == nil {
		panic("usecase: master deck: logger is required")
	}
	return &masterDeckUsecase{
		clock:      systemClock{},
		masterCG:   masterCG,
		masterCard: masterCard,
		userCard:   userCard,
		userCG:     userCG,
		roles:      roles,
		tx:         tx,
		logger:     logger,
	}
}

func (u *masterDeckUsecase) CopyMasterToUser(ctx context.Context, masterID domain.MasterCardgroupID, ownerID domain.UserID) (CopyMasterToUserResult, error) {
	var out CopyMasterToUserResult
	if err := u.tx(ctx, func(tx repository.Tx) error {
		quota, err := admitNewCardgroupTx(ctx, tx, u.userCG, u.roles, ownerID)
		if err != nil {
			return err
		}
		if out.LimitReached = cardgroupLimitInfo(quota); out.LimitReached != nil {
			return nil
		}
		cg, err := u.copyMasterToUserTx(ctx, tx, masterID, ownerID)
		if err != nil {
			return err
		}
		out.Cardgroup = cg
		return nil
	}); err != nil {
		if isContextDone(err) {
			return CopyMasterToUserResult{}, err
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			return CopyMasterToUserResult{}, translated
		}
		return CopyMasterToUserResult{}, eris.Wrap(err, "usecase: master deck: copy master to user")
	}
	return out, nil
}

func (u *masterDeckUsecase) SeedForNewUser(ctx context.Context, userID domain.UserID) ([]*domain.Cardgroup, error) {
	seeded := []*domain.Cardgroup{}
	if err := u.tx(ctx, func(tx repository.Tx) error {
		// Concurrent onboarding submissions could both see zero cardgroups without the owner lock.
		quota, err := admitNewCardgroupTx(ctx, tx, u.userCG, u.roles, userID)
		if err != nil {
			return err
		}
		if quota.Current() > 0 {
			return nil
		}

		starters, err := u.masterCG.ListPublishedDefaultStartersTx(ctx, tx)
		if err != nil {
			return eris.Wrap(err, "usecase: master deck: seed for new user: list default starters")
		}
		capacity := quota.Remaining()
		for i, m := range starters {
			cg, err := u.copyMasterToUserTx(ctx, tx, m.ID, userID)
			if errors.Is(err, repository.ErrNotFound) {
				// A starter can leave the catalog mid-signup without invalidating the rest of the batch.
				continue
			}
			if err != nil {
				return err
			}
			seeded = append(seeded, cg)
			if len(seeded) == capacity {
				if remaining := len(starters) - (i + 1); remaining > 0 {
					u.logger.WarnContext(ctx, "usecase: master deck: seed for new user: default starters exceed general-user cardgroup limit; remaining starters skipped",
						slog.String("user_id", string(userID)),
						slog.Int("limit", domain.GeneralUserCardgroupLimit),
						slog.Int("published_starters", len(starters)),
						slog.Int("skipped", remaining))
				}
				break
			}
		}
		return nil
	}); err != nil {
		if isContextDone(err) {
			return nil, err
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			return nil, translated
		}
		return nil, eris.Wrap(err, "usecase: master deck: seed for new user")
	}
	return seeded, nil
}

// A fixed error prefix would obscure which public operation failed.
func (u *masterDeckUsecase) copyMasterCardsIntoTx(
	ctx context.Context, tx repository.Tx, masterCards []*domain.MasterCard, destCG domain.CardgroupID, now time.Time,
) (repository.UpsertManyTxResult, error) {
	userCards := make([]*domain.Card, 0, len(masterCards))
	for _, mc := range masterCards {
		card, err := domain.NewCardFromValidated(destCG, mc.Front, mc.Back, mc.Position, now)
		if err != nil {
			return repository.UpsertManyTxResult{}, eris.Wrap(err, "new card from master")
		}
		userCards = append(userCards, card)
	}
	return u.userCard.UpsertManyTx(ctx, tx, userCards)
}

func (u *masterDeckUsecase) copyMasterToUserTx(ctx context.Context, tx repository.Tx, masterID domain.MasterCardgroupID, ownerID domain.UserID) (*domain.Cardgroup, error) {
	master, err := u.masterCG.FindPublishedByIDTx(ctx, tx, masterID)
	if err != nil {
		return nil, wrapInfraErr(err, "find published master cardgroup")
	}

	cards, err := u.masterCard.ListByMasterCardgroupTx(ctx, tx, masterID)
	if err != nil {
		return nil, wrapInfraErr(err, "list master cards")
	}
	// The master row lock cannot prevent deletion of the last card between reads.
	if !master.IsCatalogVisible(len(cards)) {
		return nil, eris.Wrap(repository.ErrNotFound, "master cardgroup holds no cards")
	}

	now := u.clock.Now().UTC()
	newCG, err := domain.NewCardgroup(ownerID, master.Name, now)
	if err != nil {
		return nil, eris.Wrap(err, "new cardgroup")
	}
	if err := u.userCG.CreateTx(ctx, tx, newCG); err != nil {
		return nil, wrapInfraErr(err, "create user cardgroup")
	}

	if _, err := u.copyMasterCardsIntoTx(ctx, tx, cards, newCG.ID, now); err != nil {
		return nil, err
	}

	return newCG, nil
}

func (u *masterDeckUsecase) MergeMasterIntoCardgroup(
	ctx context.Context, masterID domain.MasterCardgroupID, destCardgroupID domain.CardgroupID, ownerID domain.UserID,
) (*MergeMasterResult, error) {
	if err := authorizeOwnedCardgroup(ctx, u.userCG, destCardgroupID, ownerID, cardgroupNotFound("cardgroupId")); err != nil {
		return nil, err
	}

	var res repository.UpsertManyTxResult
	if err := u.tx(ctx, func(tx repository.Tx) error {
		master, err := u.masterCG.FindPublishedByIDTx(ctx, tx, masterID)
		if err != nil {
			return wrapInfraErr(err, "usecase: master deck: merge master into cardgroup: verify published master")
		}
		cards, err := u.masterCard.ListByMasterCardgroupTx(ctx, tx, masterID)
		if err != nil {
			return wrapInfraErr(err, "usecase: master deck: merge master into cardgroup: list master cards")
		}
		// The last card can disappear after the catalog check, making an empty merge look successful.
		if !master.IsCatalogVisible(len(cards)) {
			return eris.Wrap(repository.ErrNotFound, "usecase: master deck: merge master into cardgroup: master cardgroup holds no cards")
		}
		fronts := make([]string, len(cards))
		for i, card := range cards {
			fronts[i] = string(card.Front)
		}
		if _, err := u.userCard.FoldFrontCaseToTx(ctx, tx, string(destCardgroupID), fronts); err != nil {
			if isContextDone(err) {
				return err
			}
			return eris.Wrap(err, "usecase: master deck: merge master into cardgroup: fold case variants")
		}
		now := u.clock.Now().UTC()
		r, err := u.copyMasterCardsIntoTx(ctx, tx, cards, destCardgroupID, now)
		if err != nil {
			return err
		}
		res = r
		return nil
	}); err != nil {
		if isContextDone(err) {
			return nil, err
		}
		if errors.Is(err, repository.ErrCardDuplicateFront) {
			// A retry can see a card inserted concurrently after the case-fold snapshot.
			return nil, ucerr.NewValidationError("cardgroupId", "cardgroup changed during the merge; try again")
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			return nil, translated
		}
		return nil, eris.Wrap(err, "usecase: master deck: merge master into cardgroup")
	}

	cg, err := u.userCG.FindByID(ctx, string(destCardgroupID))
	if err != nil {
		if isContextDone(err) {
			return nil, err
		}
		if errors.Is(err, repository.ErrNotFound) {
			// Propagating ErrNotFound after a concurrent destination deletion would misidentify the master as missing.
			return nil, eris.New("usecase: master deck: merge master into cardgroup: destination cardgroup vanished after merge commit")
		}
		return nil, eris.Wrap(err, "usecase: master deck: merge master into cardgroup: find destination")
	}
	return &MergeMasterResult{Cardgroup: cg, Added: res.Inserted, Updated: res.Updated}, nil
}

func (u *masterDeckUsecase) PreviewMergeMasterIntoCardgroup(
	ctx context.Context, masterID domain.MasterCardgroupID, destCardgroupID domain.CardgroupID, ownerID domain.UserID,
) (PreviewMergeResult, error) {
	if err := authorizeOwnedCardgroup(ctx, u.userCG, destCardgroupID, ownerID, cardgroupNotFound("cardgroupId")); err != nil {
		return PreviewMergeResult{}, err
	}

	// Cards survive unpublishing, and a preview cannot hold a lock while the user decides.
	if _, err := u.masterCG.FindPublishedByID(ctx, masterID); err != nil {
		return PreviewMergeResult{}, wrapInfraErr(err, "usecase: master deck: preview merge: verify published master")
	}

	cards, err := u.masterCard.ListByMasterCardgroup(ctx, masterID)
	if err != nil {
		return PreviewMergeResult{}, wrapInfraErr(err, "usecase: master deck: preview merge: list master cards")
	}

	fronts := make([]string, len(cards))
	for i, c := range cards {
		fronts[i] = c.Front.MatchKey()
	}

	overlap, err := u.userCard.CountMatchingFrontsFold(ctx, string(destCardgroupID), fronts)
	if err != nil {
		return PreviewMergeResult{}, wrapInfraErr(err, "usecase: master deck: preview merge: count matching fronts fold")
	}

	total := int64(len(cards))
	return PreviewMergeResult{Added: total - overlap, Updated: overlap}, nil
}
