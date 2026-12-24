package loader_test

import (
	"context"
	"sync/atomic"
	"testing"

	"backend/internal/domain"
	"backend/internal/loader"
)

func TestUserPreferenceSource_SharesTheRequestLoader(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	pref := &domain.UserPreference{UserID: "u1"}
	repo := &countingUserPreferenceRepo{findByUserIDs: func(_ context.Context, ids []string) ([]*domain.UserPreference, error) {
		calls.Add(1)
		if len(ids) != 1 || ids[0] != "u1" {
			t.Errorf("unexpected keys: %v", ids)
		}
		return []*domain.UserPreference{pref}, nil
	}}
	l := &loader.Loaders{UserPreference: loader.NewUserPreferenceLoader(repo)}
	ctx := loader.WithContext(t.Context(), l)
	pending := l.UserPreference.Load(ctx, "u1")
	got, err := (loader.UserPreferenceSource{}).Load(ctx, "u1")
	if err != nil || got != pref {
		t.Fatalf("source returned %v, %v", got, err)
	}
	if direct, err := pending(); err != nil || direct != got {
		t.Fatalf("loader returned %v, %v", direct, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("repository calls = %d, want 1", calls.Load())
	}
}

func TestUserPreferenceSource_MissingRowIsNil(t *testing.T) {
	t.Parallel()
	l := &loader.Loaders{UserPreference: loader.NewUserPreferenceLoader(emptyUserPreferenceRepo())}
	ctx := loader.WithContext(t.Context(), l)
	got, err := (loader.UserPreferenceSource{}).Load(ctx, "missing")
	if got != nil || err != nil {
		t.Fatalf("got %v, %v, want nil, nil", got, err)
	}
}

func TestUserPreferenceSource_WithoutLoadersFails(t *testing.T) {
	t.Parallel()
	if _, err := (loader.UserPreferenceSource{}).Load(t.Context(), "u1"); err == nil {
		t.Fatal("expected an error without request loaders")
	}
}
