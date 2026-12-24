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

type masterDeckUsecaseFacade interface {
	CopyMasterToUserUsecase
	SeedForNewUserUsecase
	MergeMasterIntoCardgroupUsecase
	PreviewMergeMasterIntoCardgroupUsecase
}

type MasterCatalogImportUsecase interface {
	ImportMaster(ctx context.Context, rawMasterID string) (ImportMasterOutcome, error)
	MergeMaster(ctx context.Context, in MergeMasterInput) (MergeMasterOutcome, error)
	PreviewMergeMaster(ctx context.Context, in MergeMasterInput) (PreviewMergeOutcome, error)
	SeedDefaultStarters(ctx context.Context) ([]*domain.Cardgroup, error)
}

type masterCatalogImportUsecase struct {
	gate   publishedMasterGate
	deckUC masterDeckUsecaseFacade
}

func NewMasterCatalogImportUsecase(finder publishedMasterFinder, deckUC masterDeckUsecaseFacade) MasterCatalogImportUsecase {
	if deckUC == nil {
		panic("usecase: master catalog: deckUC is required")
	}
	return &masterCatalogImportUsecase{gate: newPublishedMasterGate(finder), deckUC: deckUC}
}

type MergeMasterInput struct {
	MasterCardgroupID string
	CardgroupID       string
}

type MergeMasterOutcome struct {
	Cardgroup *domain.Cardgroup
	Added     int64
	Updated   int64
	NotFound  bool
}

type PreviewMergeOutcome struct {
	Added    int64
	Updated  int64
	NotFound bool
}

type ImportMasterOutcome struct {
	Cardgroup    *domain.Cardgroup
	NotFound     bool
	LimitReached *CardgroupLimitInfo
}

func (u *masterCatalogImportUsecase) ImportMaster(ctx context.Context, rawMasterID string) (ImportMasterOutcome, error) {
	return withPublishedMaster(ctx, u.gate, rawMasterID, "usecase: master catalog: import", "copy master to user",
		ImportMasterOutcome{NotFound: true}, func(ctx context.Context, masterID domain.MasterCardgroupID, caller domain.UserID) (ImportMasterOutcome, error) {
			res, err := u.deckUC.CopyMasterToUser(ctx, masterID, caller)
			if err != nil {
				return ImportMasterOutcome{}, err
			}
			return ImportMasterOutcome{Cardgroup: res.Cardgroup, LimitReached: res.LimitReached}, nil
		})
}

func (u *masterCatalogImportUsecase) MergeMaster(ctx context.Context, in MergeMasterInput) (MergeMasterOutcome, error) {
	return withPublishedMaster(ctx, u.gate, in.MasterCardgroupID, "usecase: master catalog: merge", "merge master into cardgroup",
		MergeMasterOutcome{NotFound: true}, func(ctx context.Context, masterID domain.MasterCardgroupID, caller domain.UserID) (MergeMasterOutcome, error) {
			cardgroupID, ok := domain.ParseID[domain.CardgroupID](in.CardgroupID)
			if !ok {
				return MergeMasterOutcome{}, cardgroupNotFoundInput()
			}
			res, err := u.deckUC.MergeMasterIntoCardgroup(ctx, masterID, cardgroupID, caller)
			if err != nil {
				return MergeMasterOutcome{}, err
			}
			return MergeMasterOutcome{Cardgroup: res.Cardgroup, Added: res.Added, Updated: res.Updated}, nil
		})
}

func (u *masterCatalogImportUsecase) PreviewMergeMaster(ctx context.Context, in MergeMasterInput) (PreviewMergeOutcome, error) {
	return withPublishedMaster(ctx, u.gate, in.MasterCardgroupID, "usecase: master catalog: preview merge", "preview merge into cardgroup",
		PreviewMergeOutcome{NotFound: true}, func(ctx context.Context, masterID domain.MasterCardgroupID, caller domain.UserID) (PreviewMergeOutcome, error) {
			cardgroupID, ok := domain.ParseID[domain.CardgroupID](in.CardgroupID)
			if !ok {
				return PreviewMergeOutcome{}, cardgroupNotFoundInput()
			}
			res, err := u.deckUC.PreviewMergeMasterIntoCardgroup(ctx, masterID, cardgroupID, caller)
			if err != nil {
				return PreviewMergeOutcome{}, err
			}
			return PreviewMergeOutcome{Added: res.Added, Updated: res.Updated}, nil
		})
}

func (u *masterCatalogImportUsecase) SeedDefaultStarters(ctx context.Context) ([]*domain.Cardgroup, error) {
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return nil, err
	}
	seeded, err := u.deckUC.SeedForNewUser(ctx, domain.UserID(caller.Sub))
	if err != nil {
		if isContextDone(err) {
			return nil, err
		}
		// A missing owner means the account is gone and the client must sign out.
		if errors.Is(err, repository.ErrCardgroupOwnerNotFound) {
			return nil, ucerr.ErrUnauthenticated
		}
		return nil, eris.Wrap(err, "usecase: master catalog: seed default starters")
	}
	return seeded, nil
}
