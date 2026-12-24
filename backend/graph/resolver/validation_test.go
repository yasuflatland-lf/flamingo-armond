package resolver

import (
	"testing"

	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/auth"
	"backend/internal/usecase"
)

func TestDecodeImportPayload_EmptyCallerSub(t *testing.T) {
	t.Parallel()
	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{})
	require.Equal(t, usecase.ImportText{}, decodeImportPayload(ctx, "YQ=="))
}

func TestDecodeImportPayload_Empty(t *testing.T) {
	t.Parallel()
	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{Sub: "u1"})
	require.Equal(t, usecase.ImportText{}, decodeImportPayload(ctx, ""))
}

func TestDecodeImportPayload_Valid(t *testing.T) {
	t.Parallel()
	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{Sub: "u1"})
	require.Equal(t, usecase.ImportText{Text: "apple fruit\n\n"}, decodeImportPayload(ctx, "YXBwbGUgZnJ1aXQKCg=="))
}

func TestDecodeImportPayload_Malformed(t *testing.T) {
	t.Parallel()
	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{Sub: "u1"})
	for _, raw := range []string{"not base64!", "YQ", "YQ-=", "YQ_="} {
		require.Equal(t, usecase.ImportText{Malformed: true}, decodeImportPayload(ctx, raw), "payload: %q", raw)
	}
}

func TestToCardImportErrorKindModel_IsBijection(t *testing.T) {
	t.Parallel()

	kinds := map[usecase.CardImportErrorKind]model.CardImportErrorKind{
		usecase.CardImportErrKindHard:         model.CardImportErrorKindHard,
		usecase.CardImportErrKindFrontOnly:    model.CardImportErrorKindFrontOnly,
		usecase.CardImportErrKindBackOnly:     model.CardImportErrorKindBackOnly,
		usecase.CardImportErrKindInvalidRow:   model.CardImportErrorKindInvalidRow,
		usecase.CardImportErrKindUnrecognized: model.CardImportErrorKindUnrecognized,
		usecase.CardImportErrKindDuplicate:    model.CardImportErrorKindDuplicate,
	}
	seen := make(map[model.CardImportErrorKind]bool)
	for k, want := range kinds {
		got, err := toCardImportErrorKindModel(k)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("kind %q maps to %q, want %q", k, got, want)
		}
		if seen[got] {
			t.Errorf("multiple kinds map to %q", got)
		}
		seen[got] = true
	}
	if len(seen) != len(model.AllCardImportErrorKind) {
		t.Errorf("mapped %d kinds, want %d", len(seen), len(model.AllCardImportErrorKind))
	}
	for _, k := range model.AllCardImportErrorKind {
		if !seen[k] {
			t.Errorf("missing mapping to %q", k)
		}
	}
}

func TestToCardImportErrorKindModel_UnknownReturnsError(t *testing.T) {
	t.Parallel()

	for _, k := range []usecase.CardImportErrorKind{"", "NOT_A_KIND"} {
		if got, err := toCardImportErrorKindModel(k); err == nil {
			t.Errorf("kind %q returned %q without error", k, got)
		}
	}
}
