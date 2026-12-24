package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

const (
	masterTestDeckID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	masterTestCardID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	masterTestDestID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func malformedMasterIDs() []string {
	return []string{"{" + masterTestDeckID + "}", strings.ReplaceAll(masterTestDeckID, "-", ""), "urn:uuid:" + masterTestDeckID, "not-a-uuid"}
}

type fakePublishedMasterFinder struct {
	id     domain.MasterCardgroupID
	err    error
	called bool
}

func (f *fakePublishedMasterFinder) FindPublishedByID(_ context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
	f.called = true
	f.id = id
	if f.err != nil {
		return nil, f.err
	}
	return &domain.MasterCardgroup{ID: id, Status: domain.MasterStatusPublished}, nil
}

func unexpectedMasterRun(t *testing.T) func(context.Context, domain.MasterCardgroupID, domain.UserID) (string, error) {
	return func(context.Context, domain.MasterCardgroupID, domain.UserID) (string, error) {
		t.Fatal("delegate called")
		return "", nil
	}
}

func TestWithPublishedMaster_Unauthenticated(t *testing.T) {
	finder := &fakePublishedMasterFinder{}
	out, err := withPublishedMaster(t.Context(), newPublishedMasterGate(finder), masterTestDeckID, "op", "copy", "missing", unexpectedMasterRun(t))
	if out != "" || err != ucerr.ErrUnauthenticated || finder.called {
		t.Fatalf("out = %q, err = %v, finder called = %t", out, err, finder.called)
	}
}

func TestWithPublishedMaster_GateNotFound_SkipsRun(t *testing.T) {
	gate := newPublishedMasterGate(&fakePublishedMasterFinder{err: repository.ErrNotFound})
	out, err := withPublishedMaster(authedCtx("user"), gate, masterTestDeckID, "op", "copy", "missing", unexpectedMasterRun(t))
	if out != "missing" || err != nil {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func runWithDelegateError(t *testing.T, delegateErr error) (string, error) {
	t.Helper()
	ctx := authedCtx("user")
	gate := newPublishedMasterGate(&fakePublishedMasterFinder{})
	return withPublishedMaster(ctx, gate, masterTestDeckID, "op", "copy", "missing", func(runCtx context.Context, deckID domain.MasterCardgroupID, caller domain.UserID) (string, error) {
		if deckID != masterTestDeckID || runCtx != ctx || caller != "user" {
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
	deck, missing, err := gate.verify(t.Context(), masterTestDeckID, "lookup")
	if deck != nil || missing || !errors.Is(err, cause) || err.Error() != "lookup: failed" {
		t.Fatalf("deck = %v, missing = %t, err = %v", deck, missing, err)
	}
}

func TestPublishedMasterGate_Verify_MalformedID_ReportsMissing(t *testing.T) {
	for _, id := range malformedMasterIDs() {
		finder := &fakePublishedMasterFinder{}
		deck, missing, err := newPublishedMasterGate(finder).verify(t.Context(), id, "lookup")
		require.NoError(t, err)
		require.Nil(t, deck)
		require.True(t, missing)
		require.False(t, finder.called)
	}
}

func TestPublishedMasterGate_Verify_UpperCaseID_QueriesLowerCase(t *testing.T) {
	finder := &fakePublishedMasterFinder{}
	deck, missing, err := newPublishedMasterGate(finder).verify(t.Context(), strings.ToUpper(masterTestDeckID), "lookup")
	require.NoError(t, err)
	require.False(t, missing)
	require.True(t, finder.called)
	require.Equal(t, domain.MasterCardgroupID(masterTestDeckID), finder.id)
	require.Equal(t, finder.id, deck.ID)
}
