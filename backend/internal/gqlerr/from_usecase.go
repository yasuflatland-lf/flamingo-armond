package gqlerr

import (
	"context"
	"errors"

	"backend/internal/usecase/ucerr"
)

// Usecases observe cancellation before authentication, so reporting it as UNAUTHENTICATED would mislead operators.
func FromUsecaseError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return Cancelled(ctx, err)
	}
	if errors.Is(err, ucerr.ErrUnauthenticated) {
		return Unauthenticated()
	}
	if errors.Is(err, ucerr.ErrDisplayNameMissing) {
		return DisplayNameRequired()
	}
	if ve, ok := errors.AsType[*ucerr.ValidationError](err); ok {
		return BadUserInput(ve.Field, ve.Message)
	}
	if fe, ok := errors.AsType[*ucerr.ForbiddenError](err); ok {
		return NewForbidden(fe.Message)
	}
	return Internal(ctx, err)
}
