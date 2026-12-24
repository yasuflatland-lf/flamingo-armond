package usecase

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type MasterCatalogAdminRepository interface {
	FindByID(ctx context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	FindPageAnyStatus(
		ctx context.Context,
		after *repository.MasterCatalogCursor,
		first int,
		search *string,
	) ([]*repository.MasterCatalogItem, error)
	CountAnyStatus(ctx context.Context, search *string) (int64, error)
	CountCards(ctx context.Context, masterCardgroupID domain.MasterCardgroupID) (int64, error)
	CreateTx(ctx context.Context, tx repository.Tx, m *domain.MasterCardgroup) error
	UpdateTx(ctx context.Context, tx repository.Tx, id domain.MasterCardgroupID, patch repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error)
	DeleteTx(ctx context.Context, tx repository.Tx, id domain.MasterCardgroupID) error
	FindByIDForUpdateTx(ctx context.Context, tx repository.Tx, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	SaveLifecycleTx(ctx context.Context, tx repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error)
	CountCardsTx(ctx context.Context, tx repository.Tx, masterCardgroupID domain.MasterCardgroupID) (int64, error)
}

type MasterCatalogAdminUsecase interface {
	AdminMaster(ctx context.Context, id string) (*MasterWithCount, error)
	ListAdminConnection(ctx context.Context, in MasterCatalogConnectionInput) (*Connection[*MasterCatalogItem], error)
	CreateMaster(ctx context.Context, in CreateMasterInput) (CreateMasterOutcome, error)
	UpdateMaster(ctx context.Context, id string, in UpdateMasterInput) (UpdateMasterOutcome, error)
	PublishMaster(ctx context.Context, id string) (PublishMasterOutcome, error)
	UnpublishMaster(ctx context.Context, id string) (*MasterWithCount, error)
	DeleteMaster(ctx context.Context, id string) error
}

type masterCatalogAdminUsecase struct {
	clock     Clock
	tx        repository.TxRunner
	repo      MasterCatalogAdminRepository
	adminGate *AdminGate
}

func NewMasterCatalogAdminUsecase(tx repository.TxRunner, repo MasterCatalogAdminRepository, adminGate *AdminGate) MasterCatalogAdminUsecase {
	if repo == nil {
		panic("usecase: master catalog: repo is required")
	}
	if adminGate == nil {
		panic("usecase: master catalog: adminGate is required")
	}
	return &masterCatalogAdminUsecase{clock: systemClock{}, tx: tx, repo: repo, adminGate: adminGate}
}

type MasterWithCount struct {
	Master    *domain.MasterCardgroup
	CardCount int64
}

type CreateMasterInput struct {
	Name             string
	Description      *string
	IsDefaultStarter *bool
	SortOrder        *int
}

type UpdateMasterInput struct {
	Name             *string
	Description      *string
	IsDefaultStarter *bool
	SortOrder        *int
}

type CreateMasterOutcome struct {
	Master     *domain.MasterCardgroup
	Validation *InputValidationInfo
}

type UpdateMasterOutcome struct {
	Master     *domain.MasterCardgroup
	CardCount  int64
	Validation *InputValidationInfo
}

type PublishMasterOutcome struct {
	Master      *domain.MasterCardgroup
	CardCount   int64
	EmptyMaster bool
}

// schema-lint forbids direct validation errors in the bare-object mutation adminUnpublishMasterCardgroup.
func mapMasterAdminErr(err error, wrap string) (*InputValidationInfo, error) {
	return classifyRepoErr(err, wrap, []SentinelMapping{
		{repository.ErrNotFound, "id", "master cardgroup not found"},
		{repository.ErrMasterCardgroupDuplicateName, "name", "master cardgroup name already exists"},
	})
}

func (u *masterCatalogAdminUsecase) AdminMaster(ctx context.Context, id string) (*MasterWithCount, error) {
	const prefix = "usecase: master catalog: admin master"
	if _, err := u.adminGate.Require(ctx, prefix); err != nil {
		return nil, err
	}
	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](id)
	if !ok {
		return nil, lowerValidationInfo(mapMasterAdminErr(repository.ErrNotFound, prefix))
	}
	master, err := u.repo.FindByID(ctx, masterCardgroupID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, lowerValidationInfo(mapMasterAdminErr(err, prefix))
		}
		return nil, wrapInfraErr(err, "usecase: master catalog: admin master: find by id")
	}
	count, err := u.repo.CountCards(ctx, masterCardgroupID)
	if err != nil {
		return nil, wrapInfraErr(err, "usecase: master catalog: admin master: count cards")
	}
	return &MasterWithCount{Master: master, CardCount: count}, nil
}

func (u *masterCatalogAdminUsecase) CreateMaster(ctx context.Context, in CreateMasterInput) (CreateMasterOutcome, error) {
	const prefix = "usecase: master catalog: create master"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return CreateMasterOutcome{}, err
	}

	name, nameErr := domain.ParseCardgroupName(in.Name)
	info, err := liftValidationErr(translateCardgroupNameErr(nameErr))
	if err != nil {
		return CreateMasterOutcome{}, err
	}
	if info != nil {
		return CreateMasterOutcome{Validation: info}, nil
	}

	description, descErr := domain.ParseDescription(in.Description)
	info, err = liftValidationErr(translateDescriptionErr(descErr))
	if err != nil {
		return CreateMasterOutcome{}, err
	}
	if info != nil {
		return CreateMasterOutcome{Validation: info}, nil
	}

	now := u.clock.Now().UTC()
	m, err := domain.NewMasterCardgroup(
		name,
		description,
		derefOr(in.IsDefaultStarter, false),
		derefOr(in.SortOrder, 0),
		now,
	)
	if err != nil {
		return CreateMasterOutcome{}, eris.Wrap(err, "usecase: master catalog: create master: construct")
	}
	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		repoErr = u.repo.CreateTx(ctx, tx, m)
		return repoErr
	})
	if err == nil {
		return CreateMasterOutcome{Master: m}, nil
	}
	if isMasterWritePassthrough(err) {
		return CreateMasterOutcome{}, err
	}
	if repoErr == nil {
		return CreateMasterOutcome{}, wrapInfraErr(err, prefix+": tx")
	}
	if translated := translateTextLengthViolation(repoErr); translated != nil {
		info, err = liftValidationErr(translated)
		return CreateMasterOutcome{Validation: info}, err
	}
	info, err = mapMasterAdminErr(repoErr, prefix)
	return CreateMasterOutcome{Validation: info}, err
}

func isMasterWritePassthrough(err error) bool {
	if isContextDone(err) {
		return true
	}
	_, ok := errors.AsType[*ucerr.ForbiddenError](err)
	return ok
}

// An ApplyPatch method would enforce no additional invariants on IsDefaultStarter or SortOrder.
func (u *masterCatalogAdminUsecase) UpdateMaster(ctx context.Context, id string, in UpdateMasterInput) (UpdateMasterOutcome, error) {
	const prefix = "usecase: master catalog: update master"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return UpdateMasterOutcome{}, err
	}

	description, descErr := domain.ParseDescription(in.Description)
	info, err := liftValidationErr(translateDescriptionErr(descErr))
	if err != nil {
		return UpdateMasterOutcome{}, err
	}
	if info != nil {
		return UpdateMasterOutcome{Validation: info}, nil
	}

	patch := repository.MasterCardgroupUpdate{
		Description:      description.Ptr(),
		IsDefaultStarter: in.IsDefaultStarter,
		SortOrder:        in.SortOrder,
	}
	if in.Name != nil {
		name, nameErr := domain.ParseCardgroupName(*in.Name)
		info, err = liftValidationErr(translateCardgroupNameErr(nameErr))
		if err != nil {
			return UpdateMasterOutcome{}, err
		}
		if info != nil {
			return UpdateMasterOutcome{Validation: info}, nil
		}
		nameStr := name.String()
		patch.Name = &nameStr
	}

	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](id)
	if !ok {
		info, err = mapMasterAdminErr(repository.ErrNotFound, prefix)
		return UpdateMasterOutcome{Validation: info}, err
	}
	var out UpdateMasterOutcome
	var updateErr, countErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		out.Master, updateErr = u.repo.UpdateTx(ctx, tx, masterCardgroupID, patch)
		if updateErr != nil {
			return updateErr
		}
		out.CardCount, countErr = u.repo.CountCardsTx(ctx, tx, masterCardgroupID)
		return countErr
	})
	if err == nil {
		return out, nil
	}
	if isMasterWritePassthrough(err) {
		return UpdateMasterOutcome{}, err
	}
	if countErr != nil {
		return UpdateMasterOutcome{}, wrapInfraErr(countErr, prefix+": count cards")
	}
	if updateErr == nil {
		return UpdateMasterOutcome{}, wrapInfraErr(err, prefix+": tx")
	}
	if translated := translateTextLengthViolation(updateErr); translated != nil {
		info, err = liftValidationErr(translated)
		return UpdateMasterOutcome{Validation: info}, err
	}
	info, err = mapMasterAdminErr(updateErr, prefix)
	return UpdateMasterOutcome{Validation: info}, err
}

func (u *masterCatalogAdminUsecase) PublishMaster(ctx context.Context, id string) (PublishMasterOutcome, error) {
	const prefix = "usecase: master catalog: publish master"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return PublishMasterOutcome{}, err
	}

	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](id)
	if !ok {
		return PublishMasterOutcome{}, lowerValidationInfo(mapMasterAdminErr(repository.ErrNotFound, prefix))
	}
	var out PublishMasterOutcome
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		m, err := u.repo.FindByIDForUpdateTx(ctx, tx, masterCardgroupID)
		if err != nil {
			return lowerValidationInfo(mapMasterAdminErr(err, prefix+": find"))
		}
		count, err := u.repo.CountCardsTx(ctx, tx, masterCardgroupID)
		if err != nil {
			return wrapInfraErr(err, prefix+": count cards")
		}
		if err := m.Publish(int(count)); err != nil {
			if errors.Is(err, domain.ErrMasterCardgroupEmpty) {
				out.EmptyMaster = true
				return nil
			}
			return eris.Wrap(err, prefix)
		}
		saved, err := u.repo.SaveLifecycleTx(ctx, tx, m)
		if err != nil {
			return lowerValidationInfo(mapMasterAdminErr(err, prefix))
		}
		out = PublishMasterOutcome{Master: saved, CardCount: count}
		return nil
	})
	if err != nil {
		return PublishMasterOutcome{}, err
	}
	return out, nil
}

func (u *masterCatalogAdminUsecase) UnpublishMaster(ctx context.Context, id string) (*MasterWithCount, error) {
	const prefix = "usecase: master catalog: unpublish master"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return nil, err
	}

	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](id)
	if !ok {
		return nil, lowerValidationInfo(mapMasterAdminErr(repository.ErrNotFound, prefix))
	}
	var out *MasterWithCount
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		m, err := u.repo.FindByIDForUpdateTx(ctx, tx, masterCardgroupID)
		if err != nil {
			return lowerValidationInfo(mapMasterAdminErr(err, prefix))
		}
		m.Unpublish()
		saved, err := u.repo.SaveLifecycleTx(ctx, tx, m)
		if err != nil {
			return lowerValidationInfo(mapMasterAdminErr(err, prefix))
		}
		count, err := u.repo.CountCardsTx(ctx, tx, masterCardgroupID)
		if err != nil {
			return wrapInfraErr(err, prefix+": count cards")
		}
		out = &MasterWithCount{Master: saved, CardCount: count}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Scalar mutations are exempt from the schema-lint rule for bare objects.
func (u *masterCatalogAdminUsecase) DeleteMaster(ctx context.Context, id string) error {
	const prefix = "usecase: master catalog: delete master"
	callerID, err := u.adminGate.Require(ctx, prefix)
	if err != nil {
		return err
	}
	masterCardgroupID, ok := domain.ParseID[domain.MasterCardgroupID](id)
	if !ok {
		return lowerValidationInfo(mapMasterAdminErr(repository.ErrNotFound, prefix))
	}
	return u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		if err := u.repo.DeleteTx(ctx, tx, masterCardgroupID); err != nil {
			return lowerValidationInfo(mapMasterAdminErr(err, prefix))
		}
		return nil
	})
}

func (u *masterCatalogAdminUsecase) ListAdminConnection(
	ctx context.Context, in MasterCatalogConnectionInput,
) (*Connection[*MasterCatalogItem], error) {
	return listMasterCatalogConnection(ctx, in, "usecase: master catalog: find admin page",
		func(ctx context.Context) error {
			_, err := u.adminGate.Require(ctx, "usecase: master catalog: list admin")
			return err
		},
		u.repo.FindByID, u.repo.FindPageAnyStatus, u.repo.CountAnyStatus,
	)
}
