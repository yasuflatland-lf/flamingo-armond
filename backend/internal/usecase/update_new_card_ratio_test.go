package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

type mockNewCardRatioPrefRepo struct {
	err       error
	called    int
	gotUserID string
	gotNum    int
	gotDen    int
}

func (m *mockNewCardRatioPrefRepo) UpsertNewCardRatio(_ context.Context, userID domain.UserID, num, den int) error {
	m.called++
	m.gotUserID = string(userID)
	m.gotNum = num
	m.gotDen = den
	return m.err
}

type mockNewCardRatioUserRepo struct {
	user  *domain.User
	calls int
}

func (m *mockNewCardRatioUserRepo) FindByID(_ context.Context, _ domain.UserID) (*domain.User, error) {
	m.calls++
	return m.user, nil
}

func TestUpdateNewCardRatio_Unauthenticated(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{"missing_user", anonCtx()},
		{"empty_sub", authedCtx("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefs := &mockNewCardRatioPrefRepo{}
			users := &mockNewCardRatioUserRepo{}
			uc := NewUpdateNewCardRatio(prefs, users)

			_, err := uc.Set(tc.ctx, 5, 5)
			assertUnauthenticated(t, err)
			require.Zero(t, prefs.called)
			require.Zero(t, users.calls)
		})
	}
}

func TestUpdateNewCardRatio_Success(t *testing.T) {
	t.Parallel()

	want := &domain.User{ID: "u1"}
	prefs := &mockNewCardRatioPrefRepo{}
	users := &mockNewCardRatioUserRepo{user: want}
	uc := NewUpdateNewCardRatio(prefs, users)

	got, err := uc.Set(authedCtx("u1"), 6, 10)
	if err != nil {
		t.Fatalf("Set: unexpected error: %v", err)
	}
	if got == nil || got.ID != "u1" {
		t.Fatalf("Set: returned user ID mismatch: got %+v, want ID=%q", got, "u1")
	}
	if prefs.called != 1 {
		t.Fatalf("expected 1 UpsertNewCardRatio call, got %d", prefs.called)
	}
	if prefs.gotUserID != "u1" {
		t.Fatalf("UpsertNewCardRatio called with userID %q, want %q", prefs.gotUserID, "u1")
	}
	if prefs.gotNum != 3 || prefs.gotDen != 5 {
		t.Fatalf("UpsertNewCardRatio called with %d/%d, want reduced 3/5", prefs.gotNum, prefs.gotDen)
	}
	if users.calls != 1 {
		t.Fatalf("expected 1 FindByID call after update, got %d", users.calls)
	}
}

func TestUpdateNewCardRatio_PrefsWriteError(t *testing.T) {
	t.Parallel()

	writeErr := errors.New("db down")
	prefs := &mockNewCardRatioPrefRepo{err: writeErr}
	users := &mockNewCardRatioUserRepo{}
	uc := NewUpdateNewCardRatio(prefs, users)

	_, err := uc.Set(authedCtx("u1"), 3, 5)
	if !errors.Is(err, writeErr) {
		t.Fatalf("Set: expected error wrapping %v, got %v", writeErr, err)
	}
	assertInternalChain(t, err, "usecase: update new card ratio")
	require.Zero(t, users.calls)
	require.Equal(t, 1, prefs.called)
}

func TestUpdateNewCardRatio_InvalidRatio_FieldAttribution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		num, den  int
		wantField string
	}{
		{"numerator equals denominator", 5, 5, "numerator"},
		{"new share above cap 85%", 85, 100, "numerator"},
		{"non-positive denominator", 1, 0, "denominator"},
		{"reduced denominator over cap after reduction", 3, 303, "denominator"},
		{"denominator does not divide the default session", 5, 17, "denominator"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			prefs := &mockNewCardRatioPrefRepo{}
			users := &mockNewCardRatioUserRepo{}
			uc := NewUpdateNewCardRatio(prefs, users)

			_, err := uc.Set(authedCtx("u1"), tc.num, tc.den)
			assertValidationError(t, err, tc.wantField, "invalid new-card ratio")
			if prefs.called != 0 {
				t.Fatalf("UpsertNewCardRatio must not run for an invalid ratio; got %d calls", prefs.called)
			}
			if users.calls != 0 {
				t.Fatalf("FindByID must not run for an invalid ratio; got %d calls", users.calls)
			}
		})
	}
}

func TestTranslateNewCardRatioErr_NilAndDefaultArm(t *testing.T) {
	t.Parallel()

	if err := translateNewCardRatioErr(nil); err != nil {
		t.Fatalf("translateNewCardRatioErr(nil): want nil, got %v", err)
	}

	err := translateNewCardRatioErr(errors.New("surprise"))
	assertInternalChain(t, err, "usecase: update new card ratio: translate ratio error")
}
