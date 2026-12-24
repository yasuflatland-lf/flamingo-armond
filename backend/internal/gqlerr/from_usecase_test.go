package gqlerr_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"pgregory.net/rapid"

	"backend/internal/gqlerr"
	"backend/internal/usecase/ucerr"
)

// Avoid t.Parallel() because this helper mutates the global slog default (see .claude/rules/go-library-gotchas.md).
func silenceLogger(t *testing.T) {
	t.Helper()
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
}

func TestFromUsecaseError_Property_ClassifiesByCauseKind(t *testing.T) {
	silenceLogger(t)
	rapid.Check(t, func(t *rapid.T) {
		word := rapid.StringMatching("[a-z]{1,8}")
		field := word.Draw(t, "field")
		message := word.Draw(t, "message")
		kinds := []struct {
			cause                error
			code, message, field string
		}{
			{context.Canceled, "CANCELLED", "request cancelled", ""},
			{context.DeadlineExceeded, "CANCELLED", "request cancelled", ""},
			{ucerr.ErrUnauthenticated, "UNAUTHENTICATED", "unauthenticated", ""},
			{ucerr.ErrDisplayNameMissing, "DISPLAY_NAME_REQUIRED", "display name required", ""},
			{ucerr.NewValidationError(field, message), "BAD_USER_INPUT", message, field},
			{ucerr.NewForbiddenError(message), "FORBIDDEN", message, ""},
			{errors.New(message), "INTERNAL", "internal server error", ""},
		}
		want := rapid.SampledFrom(kinds).Draw(t, "kind")
		err := want.cause
		for range rapid.IntRange(0, 5).Draw(t, "depth") {
			err = eris.Wrap(err, "gqlerr: test")
		}
		got := gqlerr.FromUsecaseError(context.Background(), err)
		gqe, ok := errors.AsType[*gqlerror.Error](got)
		if !ok {
			t.Fatalf("got %T, want *gqlerror.Error", got)
		}
		if code := gqe.Extensions["code"]; code != want.code || gqe.Message != want.message {
			t.Fatalf("code/message = %v/%q, want %s/%q", code, gqe.Message, want.code, want.message)
		}
		value, present := gqe.Extensions["field"]
		if want.field == "" {
			if present {
				t.Fatalf("unexpected field extension: %v", value)
			}
		} else if value != want.field {
			t.Fatalf("field = %v, want %q", value, want.field)
		}
	})
}

func TestFromUsecaseError_Property_CancellationWinsOverUnauthenticated(t *testing.T) {
	silenceLogger(t)
	rapid.Check(t, func(t *rapid.T) {
		cancel := rapid.SampledFrom([]error{context.Canceled, context.DeadlineExceeded}).Draw(t, "cancellation")
		depth := rapid.IntRange(0, 3).Draw(t, "depth")
		for _, err := range []error{
			errors.Join(cancel, ucerr.ErrUnauthenticated),
			errors.Join(ucerr.ErrUnauthenticated, cancel),
		} {
			for range depth {
				err = eris.Wrap(err, "gqlerr: test")
			}
			got := gqlerr.FromUsecaseError(context.Background(), err)
			gqe, ok := errors.AsType[*gqlerror.Error](got)
			if !ok || gqe.Extensions["code"] != "CANCELLED" {
				t.Fatalf("FromUsecaseError(%v) = %+v, want CANCELLED", err, got)
			}
		}
	})
}

func TestFromUsecaseError_NilReturnsNil(t *testing.T) {
	silenceLogger(t)
	if got := gqlerr.FromUsecaseError(context.Background(), nil); got != nil {
		t.Errorf("FromUsecaseError(nil) = %v, want nil", got)
	}
}
