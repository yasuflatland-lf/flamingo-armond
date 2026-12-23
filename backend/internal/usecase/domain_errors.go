package usecase

import (
	"errors"
	"fmt"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/usecase/ucerr"
)

func invalidCharacterError(field string) error {
	return ucerr.NewValidationError(field, field+" contains a character that cannot be saved")
}

// The caller's prefix identifies the field's module in the error chain.
func translateTrinaryTextErr(err error, field string, max int, tooLong, invalidCharacter error, wrap string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, invalidCharacter) {
		return invalidCharacterError(field)
	}
	if errors.Is(err, tooLong) {
		return ucerr.NewValidationError(field, fmt.Sprintf("%s must be at most %d characters", field, max))
	}
	return eris.Wrap(err, wrap)
}

func translateBioErr(err error) error {
	return translateTrinaryTextErr(err, "bio", domain.BioMax, domain.ErrBioTooLong, domain.ErrBioInvalidCharacter, "usecase: translate bio error")
}

func translateCardErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrCardFrontRequired):
		return ucerr.NewValidationError("front", "front is required")
	case errors.Is(err, domain.ErrCardFrontInvalidCharacter):
		return invalidCharacterError("front")
	case errors.Is(err, domain.ErrCardFrontTooLong):
		return ucerr.NewValidationError("front", fmt.Sprintf("front must be at most %d characters", domain.CardTextMax))
	case errors.Is(err, domain.ErrCardBackRequired):
		return ucerr.NewValidationError("back", "back is required")
	case errors.Is(err, domain.ErrCardBackInvalidCharacter):
		return invalidCharacterError("back")
	case errors.Is(err, domain.ErrCardBackTooLong):
		return ucerr.NewValidationError("back", fmt.Sprintf("back must be at most %d characters", domain.CardTextMax))
	default:
		return eris.Wrap(err, "usecase: translate card err: unexpected domain error")
	}
}

func translateCardgroupNameErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrCardgroupNameRequired):
		return ucerr.NewValidationError("name", "name is required")
	case errors.Is(err, domain.ErrCardgroupNameInvalidCharacter):
		return invalidCharacterError("name")
	case errors.Is(err, domain.ErrCardgroupNameTooLong):
		return ucerr.NewValidationError("name", fmt.Sprintf("name must be at most %d characters", domain.CardgroupNameMax))
	default:
		return eris.Wrap(err, "usecase: translate cardgroup name error")
	}
}

func translateDescriptionErr(err error) error {
	return translateTrinaryTextErr(err, "description", domain.DescriptionMax, domain.ErrDescriptionTooLong, domain.ErrDescriptionInvalidCharacter, "usecase: translate description error")
}

func translateDisplayNameErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrDisplayNameRequired):
		return ucerr.NewValidationError("displayName", "displayName is required")
	case errors.Is(err, domain.ErrDisplayNameInvalidCharacter):
		return invalidCharacterError("displayName")
	case errors.Is(err, domain.ErrDisplayNameTooLong):
		return ucerr.NewValidationError("displayName", fmt.Sprintf("displayName must be at most %d characters", domain.DisplayNameMax))
	case errors.Is(err, domain.ErrDisplayNameReserved):
		return ucerr.NewValidationError("displayName", "displayName is reserved")
	default:
		return eris.Wrap(err, "usecase: translate display name error")
	}
}

func translateRoleNameErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrRoleNameRequired):
		return ucerr.NewValidationError("name", "name is required")
	case errors.Is(err, domain.ErrRoleNameTooLong):
		return ucerr.NewValidationError("name", fmt.Sprintf("name must be at most %d characters", domain.RoleNameMax))
	case errors.Is(err, domain.ErrRoleNameInvalid):
		return ucerr.NewValidationError("name", "name must contain only lowercase letters, digits, '_' or '-'")
	default:
		return eris.Wrap(err, "usecase: translate role name error")
	}
}
