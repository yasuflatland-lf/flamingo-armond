package usecase

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type fakePublishedMasterFinder struct {
	err    error
	called bool
}

func (f *fakePublishedMasterFinder) FindPublishedByID(context.Context, domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
	f.called = true
	if f.err != nil {
		return nil, f.err
	}
	return &domain.MasterCardgroup{}, nil
}

func unexpectedMasterRun(t *testing.T) func(context.Context, domain.UserID) (string, error) {
	return func(context.Context, domain.UserID) (string, error) {
		t.Fatal("delegate called")
		return "", nil
	}
}

func TestWithPublishedMaster_Unauthenticated(t *testing.T) {
	finder := &fakePublishedMasterFinder{}
	out, err := withPublishedMaster(t.Context(), newPublishedMasterGate(finder), "master", "op", "copy", "missing", unexpectedMasterRun(t))
	if out != "" || err != ucerr.ErrUnauthenticated || finder.called {
		t.Fatalf("out = %q, err = %v, finder called = %t", out, err, finder.called)
	}
}

func TestWithPublishedMaster_GateNotFound_SkipsRun(t *testing.T) {
	gate := newPublishedMasterGate(&fakePublishedMasterFinder{err: repository.ErrNotFound})
	out, err := withPublishedMaster(authedCtx("user"), gate, "master", "op", "copy", "missing", unexpectedMasterRun(t))
	if out != "missing" || err != nil {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func runWithDelegateError(t *testing.T, delegateErr error) (string, error) {
	t.Helper()
	ctx := authedCtx("user")
	gate := newPublishedMasterGate(&fakePublishedMasterFinder{})
	return withPublishedMaster(ctx, gate, "master", "op", "copy", "missing", func(runCtx context.Context, caller domain.UserID) (string, error) {
		if runCtx != ctx || caller != "user" {
			t.Fatal("delegate did not receive the original context and authenticated user")
		}
		return "partial", delegateErr
	})
}

func TestWithPublishedMaster_DelegateNotFound_CollapsesToNotFound(t *testing.T) {
	out, err := runWithDelegateError(t, fmt.Errorf("recheck: %w", repository.ErrNotFound))
	if out != "missing" || err != nil {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestWithPublishedMaster_OwnerNotFound_Unauthenticated(t *testing.T) {
	out, err := runWithDelegateError(t, errors.Join(repository.ErrCardgroupOwnerNotFound, repository.ErrNotFound))
	if out != "" || err != ucerr.ErrUnauthenticated {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestWithPublishedMaster_ContextErrorPassesThroughUnwrapped(t *testing.T) {
	ctxErr := fmt.Errorf("copy: %w", context.Canceled)
	out, err := runWithDelegateError(t, ctxErr)
	if out != "" || err != ctxErr {
		t.Fatalf("out = %q, err = %v, want original context error", out, err)
	}
}

func TestWithPublishedMaster_OtherErrorWrappedWithOpAndDelegate(t *testing.T) {
	cause := errors.New("failed")
	out, err := runWithDelegateError(t, cause)
	if out != "" || !errors.Is(err, cause) || err.Error() != "op: copy: failed" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestPublishedMasterGate_InfraErrorWrappedWithCallerPrefix(t *testing.T) {
	cause := errors.New("failed")
	gate := newPublishedMasterGate(&fakePublishedMasterFinder{err: cause})
	deck, missing, err := gate.verify(t.Context(), "master", "lookup")
	if deck != nil || missing || !errors.Is(err, cause) || err.Error() != "lookup: failed" {
		t.Fatalf("deck = %v, missing = %t, err = %v", deck, missing, err)
	}
}
