package usecase

import (
	"errors"
	"fmt"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// A concurrent delete can remove the duplicate between the failed INSERT and the lookup.
func recoverDuplicateFront(
	lookup func() (existingID, existingBack string, err error),
	wrapPrefix string,
) (*DuplicateCardInfo, error) {
	existingID, existingBack, err := lookup()
	if err != nil {
		return nil, wrapInfraErr(err, wrapPrefix)
	}
	return &DuplicateCardInfo{
		ExistingID:   existingID,
		ExistingBack: existingBack,
	}, nil
}

type cardFaceMutator interface {
	UpdateFront(domain.CardText) error
	UpdateBack(domain.CardText) error
}

// Rejecting parsed CardText signals an aggregate invariant violation, so BAD_USER_INPUT would blame the client.
func stageCardFacePatch(target cardFaceMutator, front, back *string, wrapPrefix string) (frontPatch, backPatch *string, info *InputValidationInfo, err error) {
	frontPatch, info, err = stageCardText(front, domain.ParseCardFront,
		func(text domain.CardText) (string, error) {
			if err := target.UpdateFront(text); err != nil {
				return "", wrapInfraErr(err, wrapPrefix+": update front")
			}
			return text.String(), nil
		})
	if err != nil || info != nil {
		return nil, nil, info, err
	}
	backPatch, info, err = stageCardText(back, domain.ParseCardBack,
		func(text domain.CardText) (string, error) {
			if err := target.UpdateBack(text); err != nil {
				return "", wrapInfraErr(err, wrapPrefix+": update back")
			}
			return text.String(), nil
		})
	return frontPatch, backPatch, info, err
}

// UpdateCardResult and UpdateMasterCardResult have no duplicate variant.
func mapCardFaceUpdateErr(err error, wrap string) error {
	if errors.Is(err, repository.ErrCardDuplicateFront) {
		return ucerr.NewValidationError("front", "A card with this front already exists in this cardgroup")
	}
	if translated := translateTextLengthViolation(err); translated != nil {
		return translated
	}
	return wrapInfraErr(err, wrap)
}

func stageCardText(
	in *string,
	parse func(string) (domain.CardText, error),
	apply func(domain.CardText) (string, error),
) (*string, *InputValidationInfo, error) {
	if in == nil {
		return nil, nil, nil
	}
	text, err := parse(*in)
	if err != nil {
		info, liftErr := liftValidationErr(translateCardErr(err))
		if liftErr != nil {
			return nil, nil, liftErr
		}
		return nil, info, nil
	}
	s, err := apply(text)
	if err != nil {
		return nil, nil, err
	}
	return &s, nil, nil
}

func checkBulkDeleteCap(ids []string) error {
	if len(ids) > maxBulkDelete {
		return ucerr.NewValidationError("ids", fmt.Sprintf("at most %d ids per call", maxBulkDelete))
	}
	return nil
}

func bulkDeleteCards[T domain.IDType](
	ids []string,
	del func(valid []T) (int64, error),
	onPartial func(requested int, deleted int64),
) (int64, error) {
	if err := checkBulkDeleteCap(ids); err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	valid := parseIDs[T](ids)
	if len(valid) == 0 {
		return 0, nil
	}
	deleted, err := del(valid)
	if err != nil {
		return 0, err
	}
	if deleted < int64(len(ids)) {
		onPartial(len(ids), deleted)
	}
	return deleted, nil
}

func parseIDs[T domain.IDType](raw []string) []T {
	valid := make([]T, 0, len(raw))
	for _, s := range raw {
		if id, ok := domain.ParseID[T](s); ok {
			valid = append(valid, id)
		}
	}
	return valid
}
