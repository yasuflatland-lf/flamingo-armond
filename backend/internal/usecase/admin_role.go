package usecase

import (
	"context"
	"errors"
	"fmt"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type AdminRoleUsecase interface {
	List(ctx context.Context) ([]*domain.Role, error)
	Get(ctx context.Context, id string) (*domain.Role, error)
	Create(ctx context.Context, name string) (CreateRoleOutcome, error)
	Update(ctx context.Context, id, name string) (UpdateRoleOutcome, error)
	Delete(ctx context.Context, id string) error
}

type CreateRoleOutcome struct {
	Role       *domain.Role
	Validation *InputValidationInfo
}

type adminRoleRepoForCRUD interface {
	FindByID(ctx context.Context, id domain.RoleID) (*domain.Role, error)
	FindByIDForUpdateTx(ctx context.Context, tx repository.Tx, id domain.RoleID) (*domain.Role, error)
	CreateTx(ctx context.Context, tx repository.Tx, role *domain.Role) error
	UpdateTx(ctx context.Context, tx repository.Tx, id domain.RoleID, name domain.RoleName) (*domain.Role, error)
	DeleteTx(ctx context.Context, tx repository.Tx, id domain.RoleID) error
	ListAll(ctx context.Context) ([]*domain.Role, error)
}

type adminRoleUsecase struct {
	tx        repository.TxRunner
	roles     adminRoleRepoForCRUD
	adminGate *AdminGate
}

func NewAdminRole(tx repository.TxRunner, roles adminRoleRepoForCRUD, adminGate *AdminGate) AdminRoleUsecase {
	if adminGate == nil {
		panic("usecase: admin role: adminGate is required")
	}
	return &adminRoleUsecase{tx: tx, roles: roles, adminGate: adminGate}
}

func (u *adminRoleUsecase) List(ctx context.Context) ([]*domain.Role, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: admin role: check admin"); err != nil {
		return nil, err
	}
	roles, err := u.roles.ListAll(ctx)
	if err != nil {
		return nil, wrapInfraErr(err, "usecase: admin role list")
	}
	return roles, nil
}

func (u *adminRoleUsecase) Get(ctx context.Context, id string) (*domain.Role, error) {
	if _, err := u.adminGate.Require(ctx, "usecase: admin role: check admin"); err != nil {
		return nil, err
	}
	roleID, ok := domain.ParseID[domain.RoleID](id)
	if !ok {
		return nil, nil
	}
	role, err := u.roles.FindByID(ctx, roleID)
	if err != nil {
		if errors.Is(err, repository.ErrRoleNotFound) {
			return nil, nil
		}
		return nil, wrapInfraErr(err, "usecase: admin role get")
	}
	return role, nil
}

func (u *adminRoleUsecase) Create(ctx context.Context, name string) (CreateRoleOutcome, error) {
	callerID, err := u.adminGate.Require(ctx, "usecase: admin role: check admin")
	if err != nil {
		return CreateRoleOutcome{}, err
	}
	parsed, err := domain.ParseRoleName(name)
	if err != nil {
		info, perr := liftValidationErr(translateRoleNameErr(err))
		if perr != nil {
			return CreateRoleOutcome{}, perr
		}
		return CreateRoleOutcome{Validation: info}, nil
	}
	role, err := domain.NewRole(parsed)
	if err != nil {
		return CreateRoleOutcome{}, wrapInfraErr(err, "usecase: admin role create: new role")
	}
	const prefix = "usecase: admin role create"
	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		repoErr = u.roles.CreateTx(ctx, tx, role)
		return repoErr
	})
	if err != nil {
		info, err := mapAdminRoleTxError(err, repoErr, "name", prefix, prefix)
		return CreateRoleOutcome{Validation: info}, err
	}
	return CreateRoleOutcome{Role: role}, nil
}

type UpdateRoleOutcome struct {
	Role               *domain.Role
	Validation         *InputValidationInfo
	SystemRoleConflict *SystemRoleConflictInfo
}

type SystemRoleConflictInfo struct {
	ID   string
	Name string
}

func (u *adminRoleUsecase) Update(ctx context.Context, id, name string) (UpdateRoleOutcome, error) {
	callerID, err := u.adminGate.Require(ctx, "usecase: admin role: check admin")
	if err != nil {
		return UpdateRoleOutcome{}, err
	}
	parsed, err := domain.ParseRoleName(name)
	if err != nil {
		info, perr := liftValidationErr(translateRoleNameErr(err))
		if perr != nil {
			return UpdateRoleOutcome{}, perr
		}
		return UpdateRoleOutcome{Validation: info}, nil
	}

	const prefix = "usecase: admin role update"
	operation := prefix + ": find"
	roleID, ok := domain.ParseID[domain.RoleID](id)
	if !ok {
		info, err := mapAdminRoleError(repository.ErrRoleNotFound, "id", operation)
		return UpdateRoleOutcome{Validation: info}, err
	}

	var out UpdateRoleOutcome
	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		existing, err := u.roles.FindByIDForUpdateTx(ctx, tx, roleID)
		if err != nil {
			repoErr = err
			return err
		}
		if err := existing.Rename(parsed); err != nil {
			if !errors.Is(err, domain.ErrSystemRoleImmutable) {
				return wrapInfraErr(err, prefix+": rename")
			}
			out.SystemRoleConflict = &SystemRoleConflictInfo{ID: string(existing.ID), Name: string(existing.Name)}
			return nil
		}
		operation = prefix
		out.Role, repoErr = u.roles.UpdateTx(ctx, tx, roleID, existing.Name)
		return repoErr
	})
	if err != nil {
		info, err := mapAdminRoleTxError(err, repoErr, "id", prefix, operation)
		return UpdateRoleOutcome{Validation: info}, err
	}
	return out, nil
}

// Losing admin would lock all operators out of the management API.
// Deployments may reference general by name.
// Migrations provision system roles by name, so the guard must use names too.
func (u *adminRoleUsecase) Delete(ctx context.Context, id string) error {
	callerID, err := u.adminGate.Require(ctx, "usecase: admin role: check admin")
	if err != nil {
		return err
	}

	const prefix = "usecase: admin role delete"
	operation := prefix + ": find"
	roleID, ok := domain.ParseID[domain.RoleID](id)
	if !ok {
		return lowerValidationInfo(mapAdminRoleError(repository.ErrRoleNotFound, "id", operation))
	}

	var repoErr error
	err = u.adminGate.RunWriteTx(ctx, u.tx, callerID, prefix, func(tx repository.Tx) error {
		existing, err := u.roles.FindByIDForUpdateTx(ctx, tx, roleID)
		if err != nil {
			repoErr = err
			return err
		}
		if err := existing.EnsureMutable(); err != nil {
			if !errors.Is(err, domain.ErrSystemRoleImmutable) {
				return wrapInfraErr(err, prefix+": guard")
			}
			return ucerr.NewForbiddenError(fmt.Sprintf("cannot delete system role %q", existing.Name))
		}
		operation = prefix
		repoErr = u.roles.DeleteTx(ctx, tx, roleID)
		return repoErr
	})
	if err != nil {
		return lowerValidationInfo(mapAdminRoleTxError(err, repoErr, "id", prefix, operation))
	}
	return nil
}

func mapAdminRoleTxError(err, repoErr error, field, prefix, operation string) (*InputValidationInfo, error) {
	if isContextDone(err) {
		return nil, err
	}
	if _, ok := errors.AsType[*ucerr.ForbiddenError](err); ok {
		return nil, err
	}
	if repoErr != nil {
		return mapAdminRoleError(repoErr, field, operation)
	}
	return nil, wrapInfraErr(err, prefix+": tx")
}

func mapAdminRoleError(err error, notFoundField, wrap string) (*InputValidationInfo, error) {
	return classifyRepoErr(err, wrap, []SentinelMapping{
		{repository.ErrRoleNotFound, notFoundField, "role not found"},
		{repository.ErrRoleDuplicate, "name", "role name already exists"},
	})
}

func lowerValidationInfo(info *InputValidationInfo, err error) error {
	if err != nil {
		return err
	}
	if info != nil {
		return ucerr.NewValidationError(info.Field, info.Message)
	}
	return nil
}
