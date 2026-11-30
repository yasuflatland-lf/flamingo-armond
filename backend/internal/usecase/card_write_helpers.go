package usecase

import (
	"errors"
	"fmt"

	"github.com/google/uuid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// recoverDuplicateFront performs the Postgres 23505 duplicate-front recovery shared
// by the user-card (card.go) and master-card (master_card.go) create paths. The caller
// has already matched repository.ErrCardDuplicateFront; this helper runs the follow-up
// lookup of the colliding row (supplied as a closure so each caller uses its own
// aggregate-specific repository method and conflict key) and returns the existing card's
// identity as a *DuplicateCardInfo. The duplicate is surfaced as data, not an error, so
// the resolver maps it to the *DuplicateFrontError union variant.
//
// A failed re-lookup is surfaced as an error: context-cancellation identity is pinned —
// the bare context.Canceled / context.DeadlineExceeded is returned unwrapped, so
// errors.Is(err, context.Canceled) holds AND err == context.Canceled (the identity is
// not lost inside an eris chain). Any other lookup failure is wrapped with the
// caller-supplied wrapPrefix. Per the error-wrapping rule, this shared helper never
// hardcodes a fixed layer prefix — the prefix travels from the caller so the error_chain
// names the file that performed the operation. The lookup may race with a concurrent
// delete (the duplicate row vanished between the failed INSERT and this SELECT) or fail
// for an unrelated DB reason; either way it is INTERNAL so the client can retry.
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

// cardFaceMutator is satisfied by *domain.Card and *domain.MasterCard.
type cardFaceMutator interface {
	UpdateFront(domain.CardText) error
	UpdateBack(domain.CardText) error
}

// stageCardFacePatch applies each supplied face and stages its trimmed text.
// It stops on front validation failure or error before evaluating or applying back.
// The target is a loaded user card or a transient *domain.MasterCard that avoids
// a FindByID round-trip. In stageCardText, ParseCardText reports empty or overlong
// input through validation. If UpdateFront or UpdateBack rejects a parsed CardText,
// the aggregate has violated an invariant. Using translateCardErr would wrongly
// blame the client with BAD_USER_INPUT. wrapInfraErr reports the failure as INTERNAL
// and uses the caller's prefix with the suffix ": update front" or ": update back".
func stageCardFacePatch(target cardFaceMutator, front, back *string, wrapPrefix string) (frontPatch, backPatch *string, info *InputValidationInfo, err error) {
	frontPatch, info, err = stageCardText(front, domain.ErrCardFrontRequired, domain.ErrCardFrontTooLong,
		func(text domain.CardText) (string, error) {
			if err := target.UpdateFront(text); err != nil {
				return "", wrapInfraErr(err, wrapPrefix+": update front")
			}
			return text.String(), nil
		})
	if err != nil || info != nil {
		return nil, nil, info, err
	}
	backPatch, info, err = stageCardText(back, domain.ErrCardBackRequired, domain.ErrCardBackTooLong,
		func(text domain.CardText) (string, error) {
			if err := target.UpdateBack(text); err != nil {
				return "", wrapInfraErr(err, wrapPrefix+": update back")
			}
			return text.String(), nil
		})
	return frontPatch, backPatch, info, err
}

// mapCardFaceUpdateErr treats a rename to an existing front as a mistake the user
// can correct. UpdateCardResult and UpdateMasterCardResult lack a duplicate variant,
// so the error channel carries BAD_USER_INPUT on "front". For other errors it tries
// translateTextLengthViolation, then calls wrapInfraErr(err, wrap), which passes
// context errors through unchanged. Callers handle their own mappings first,
// including ErrNotFound as an "id" validation error for master cards.
func mapCardFaceUpdateErr(err error, wrap string) error {
	if errors.Is(err, repository.ErrCardDuplicateFront) {
		return ucerr.NewValidationError("front", "A card with this front already exists in this cardgroup")
	}
	if translated := translateTextLengthViolation(err); translated != nil {
		return translated
	}
	return wrapInfraErr(err, wrap)
}

// stageCardText validates one optional face. An omitted face leaves the target
// unchanged and returns (nil, nil, nil). For parsed text, stageCardFacePatch's
// apply closure mutates the aggregate and wraps mutation errors with its caller's prefix.
//
// Exactly one of the three return values is non-nil on any non-nil-input call:
//   - (staged, nil, nil)  success: caller assigns patch.Front/Back = staged.
//   - (nil, info, nil)    the field failed validation: caller returns its
//     Outcome{Validation: info} data result (business failure as data, not error).
//   - (nil, nil, err)     a hard error (non-validation ParseCardText failure, or an apply
//     failure): caller returns Outcome{}, err.
func stageCardText(
	in *string,
	requiredErr, tooLongErr error,
	apply func(domain.CardText) (string, error),
) (*string, *InputValidationInfo, error) {
	if in == nil {
		return nil, nil, nil
	}
	text, err := domain.ParseCardText(*in, requiredErr, tooLongErr)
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

// checkBulkDeleteCap enforces the shared per-call id cap for the two bulk-delete paths
// (cardUsecase.BulkDelete, masterCardUsecase.DeleteMasterCards). It returns a
// BAD_USER_INPUT validation error on "ids" when the batch exceeds maxBulkDelete, and nil
// otherwise. The empty-slice short-circuit stays at each caller because the follow-on
// action differs (a transaction vs. a direct DeleteMany) even though both return (0, nil).
func checkBulkDeleteCap(ids []string) error {
	if len(ids) > maxBulkDelete {
		return ucerr.NewValidationError("ids", fmt.Sprintf("at most %d ids per call", maxBulkDelete))
	}
	return nil
}

// filterParseableIDs drops ids that are not valid UUIDs. The id columns are
// uuid-typed, so a malformed id cannot match any row; dropping it preserves
// the documented silent-skip semantics instead of aborting the whole batch
// with SQLSTATE 22P02. Uses uuid.Validate because domain deliberately ships
// no ID parser (opaque-handle contract, domain/id_types.go).
func filterParseableIDs(ids []string) []string {
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if uuid.Validate(id) == nil {
			valid = append(valid, id)
		}
	}
	return valid
}
