package usecase

import (
	"errors"
	"fmt"

	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// Even text within the grapheme limit can exceed database limits, so learners need a length message.
func translateTextLengthViolation(err error) error {
	if v, ok := errors.AsType[*repository.TextLengthViolationError](err); ok {
		return ucerr.NewValidationError(v.Field, fmt.Sprintf("%s is too long", v.Field))
	}
	return nil
}

func translateMasterCardgroupNotFound(err error) error {
	if errors.Is(err, repository.ErrMasterCardgroupNotFound) {
		return ucerr.NewValidationError("masterCardgroupId", "master cardgroup not found")
	}
	return nil
}

// The cardgroup can be deleted between the ownership check and the insert.
func translateCardCardgroupNotFound(err error) error {
	if errors.Is(err, repository.ErrCardCardgroupNotFound) {
		return ucerr.NewValidationError("cardgroupId", "cardgroup not found")
	}
	return nil
}

type SentinelMapping struct {
	Sentinel error
	Field    string
	Message  string
}

func classifyRepoErr(err error, wrap string, mappings []SentinelMapping) (*InputValidationInfo, error) {
	for _, m := range mappings {
		if errors.Is(err, m.Sentinel) {
			return NewInputValidationInfo(m.Field, m.Message), nil
		}
	}
	return nil, wrapInfraErr(err, wrap)
}
