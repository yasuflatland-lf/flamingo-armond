package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

func assertUnauthenticated(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ucerr.ErrUnauthenticated) {
		t.Fatalf("assertUnauthenticated: expected errors.Is(err, ErrUnauthenticated)=true, got err=%v (%T)", err, err)
	}
}

func assertValidationError(t *testing.T, err error, field, message string) {
	t.Helper()
	ve, ok := errors.AsType[*ucerr.ValidationError](err)
	if !ok {
		t.Fatalf("assertValidationError: expected *ucerr.ValidationError in chain, got %T: %v", err, err)
	}
	if field != "" && ve.Field != field {
		t.Fatalf("assertValidationError: Field: want %q, got %q", field, ve.Field)
	}
	if message != "" && ve.Message != message {
		t.Fatalf("assertValidationError: Message: want %q, got %q", message, ve.Message)
	}
}

func assertForbidden(t *testing.T, err error, message string) {
	t.Helper()
	fe, ok := errors.AsType[*ucerr.ForbiddenError](err)
	if !ok {
		t.Fatalf("assertForbidden: expected *ucerr.ForbiddenError in chain, got %T: %v", err, err)
	}
	if message != "" && fe.Message != message {
		t.Fatalf("assertForbidden: Message: want %q, got %q", message, fe.Message)
	}
}

func assertCancelled(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("assertCancelled: expected context.Canceled or context.DeadlineExceeded in chain, got %T: %v", err, err)
	}
}

func assertInternalChain(t *testing.T, err error, wantSubstr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("assertInternalChain: expected non-nil error")
	}
	if errors.Is(err, ucerr.ErrUnauthenticated) {
		t.Fatalf("assertInternalChain: error is ErrUnauthenticated, not internal-class: %v", err)
	}
	if _, ok := errors.AsType[*ucerr.ValidationError](err); ok {
		t.Fatalf("assertInternalChain: error is *ucerr.ValidationError, not internal-class: %v", err)
	}
	if _, ok := errors.AsType[*ucerr.ForbiddenError](err); ok {
		t.Fatalf("assertInternalChain: error is *ucerr.ForbiddenError, not internal-class: %v", err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("assertInternalChain: error is context-cancelled, not internal-class: %v", err)
	}

	unpacked := eris.Unpack(err)

	var frames []string
	for _, link := range unpacked.ErrChain {
		frames = append(frames, link.Msg)
	}
	if unpacked.ErrRoot.Msg != "" {
		frames = append(frames, unpacked.ErrRoot.Msg)
	}
	if unpacked.ErrExternal != nil {
		frames = append(frames, unpacked.ErrExternal.Error())
	}

	for _, f := range frames {
		if strings.Contains(f, wantSubstr) {
			return
		}
	}
	t.Fatalf("assertInternalChain: no frame contains %q; frames: %v", wantSubstr, frames)
}

func TestAssertUnauthenticated_Passes(t *testing.T) {
	t.Parallel()
	assertUnauthenticated(t, ucerr.ErrUnauthenticated)
	assertUnauthenticated(t, eris.Wrap(ucerr.ErrUnauthenticated, "outer"))
}

func TestAssertValidationError_Passes(t *testing.T) {
	t.Parallel()
	err := &ucerr.ValidationError{Field: "name", Message: "required"}
	assertValidationError(t, err, "name", "required")
	assertValidationError(t, err, "name", "")
	assertValidationError(t, err, "", "")
}

func TestAssertForbidden_Passes(t *testing.T) {
	t.Parallel()
	err := &ucerr.ForbiddenError{Message: "no access"}
	assertForbidden(t, err, "no access")
	assertForbidden(t, err, "")
}

func TestAssertCancelled_Passes(t *testing.T) {
	t.Parallel()
	assertCancelled(t, context.Canceled)
	assertCancelled(t, context.DeadlineExceeded)
	assertCancelled(t, eris.Wrap(context.Canceled, "outer"))
}

func TestAssertInternalChain_Passes(t *testing.T) {
	t.Parallel()
	base := errors.New("db: timeout")
	err := eris.Wrap(base, "usecase: fetch user")
	assertInternalChain(t, err, "usecase: fetch user")
	assertInternalChain(t, err, "db: timeout")
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

type mockAdminChecker struct {
	isAdmin bool
	err     error
}

func (m *mockAdminChecker) IsAdmin(_ context.Context, _ domain.UserID) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.isAdmin, nil
}

type fakeTx struct{ repository.Tx }

// The mock repository ignores the transaction, so nil is sufficient.
func fakeTxRunner() repository.TxRunner {
	return func(_ context.Context, fn func(tx repository.Tx) error) error {
		return fn(nil)
	}
}
