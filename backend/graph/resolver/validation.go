package resolver

import (
	"context"
	"encoding/base64"

	"github.com/rotisserie/eris"

	"backend/graph/model"
	"backend/internal/auth"
	"backend/internal/usecase"
)

func decodeImportPayload(ctx context.Context, raw string) usecase.ImportText {
	caller := auth.UserFrom(ctx)
	if caller == nil || caller.Sub == "" || raw == "" {
		return usecase.ImportText{}
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return usecase.ImportText{Malformed: true}
	}
	return usecase.ImportText{Text: string(decoded)}
}

func toCardImportErrorKindModel(k usecase.CardImportErrorKind) (model.CardImportErrorKind, error) {
	switch k {
	case usecase.CardImportErrKindHard:
		return model.CardImportErrorKindHard, nil
	case usecase.CardImportErrKindFrontOnly:
		return model.CardImportErrorKindFrontOnly, nil
	case usecase.CardImportErrKindBackOnly:
		return model.CardImportErrorKindBackOnly, nil
	case usecase.CardImportErrKindUnrecognized:
		return model.CardImportErrorKindUnrecognized, nil
	case usecase.CardImportErrKindInvalidRow:
		return model.CardImportErrorKindInvalidRow, nil
	case usecase.CardImportErrKindDuplicate:
		return model.CardImportErrorKindDuplicate, nil
	default:
		return "", eris.Errorf("resolver: unknown card import error kind %q", k)
	}
}

func toCardImportValidationResultModel(out usecase.ValidateCardImportOutcome) (*model.CardImportValidationResult, error) {
	errs, err := toCardImportErrors(out.Errors)
	if err != nil {
		return nil, err
	}
	parsed := make([]*model.ParsedCard, 0, len(out.ParsedCards))
	for _, w := range out.ParsedCards {
		parsed = append(parsed, &model.ParsedCard{Front: w.Front, Back: w.Back, Line: w.Line})
	}
	return &model.CardImportValidationResult{
		Valid:       out.Valid,
		ParsedCards: parsed,
		Errors:      errs,
	}, nil
}

func toCardImportErrors(errs []usecase.CardImportError) ([]*model.CardImportError, error) {
	out := make([]*model.CardImportError, 0, len(errs))
	for _, e := range errs {
		kind, err := toCardImportErrorKindModel(e.Kind)
		if err != nil {
			return nil, err
		}
		out = append(out, &model.CardImportError{
			Line:    e.Line,
			Message: e.Message,
			Kind:    kind,
		})
	}
	return out, nil
}
