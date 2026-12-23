package gqlerr

import (
	"context"
	"log/slog"

	"github.com/vektah/gqlparser/v2/gqlerror"

	"backend/internal/logging"
)

type Code string

const (
	CodeDisplayNameRequired Code = "DISPLAY_NAME_REQUIRED"
	CodeUnauthenticated     Code = "UNAUTHENTICATED"
	CodeBadUserInput        Code = "BAD_USER_INPUT"
	CodeInternal            Code = "INTERNAL"
	CodeForbidden           Code = "FORBIDDEN"
	CodeCancelled           Code = "CANCELLED"
)

func Unauthenticated() *gqlerror.Error {
	return &gqlerror.Error{
		Message: "unauthenticated",
		Extensions: map[string]any{
			"code": string(CodeUnauthenticated),
		},
	}
}

func DisplayNameRequired() *gqlerror.Error {
	return &gqlerror.Error{
		Message:    "display name required",
		Extensions: map[string]any{"code": string(CodeDisplayNameRequired)},
	}
}

func BadUserInput(field, message string) *gqlerror.Error {
	return &gqlerror.Error{
		Message: message,
		Extensions: map[string]any{
			"code":  string(CodeBadUserInput),
			"field": field,
		},
	}
}

// Keep triage context in logs to help operators distinguish known races from regressions without leaking details to clients.
func Internal(ctx context.Context, err error, attrs ...slog.Attr) *gqlerror.Error {
	logging.LogError(ctx, slog.Default(), "internal error", err, attrs...)
	return &gqlerror.Error{
		Message: "internal server error",
		Extensions: map[string]any{
			"code": string(CodeInternal),
		},
	}
}

// Keep the message generic to avoid exposing sensitive details to clients.
func NewForbidden(msg string) *gqlerror.Error {
	return &gqlerror.Error{
		Message: msg,
		Extensions: map[string]any{
			"code": string(CodeForbidden),
		},
	}
}

// Pass the original error to preserve the eris chain.
func Cancelled(ctx context.Context, err error) *gqlerror.Error {
	logging.LogWarn(ctx, slog.Default(), "request cancelled", err)
	return &gqlerror.Error{
		Message: "request cancelled",
		Extensions: map[string]any{
			"code": string(CodeCancelled),
		},
	}
}
