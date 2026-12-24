package resolver

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/domain"
	"backend/internal/usecase"
)

func TestToUserModel_FullMapping(t *testing.T) {
	t.Parallel()

	user := &domain.User{
		ID:          "u-5",
		DisplayName: new(domain.DisplayName("Grace")),
		Bio:         domain.BioFromPtr(new("History teacher")),
		AvatarURL:   new("https://example.com/avatar.png"),
		Version:     7,
	}

	assert.Equal(t, &model.User{
		ID:          "u-5",
		DisplayName: new("Grace"),
		Bio:         new("History teacher"),
		AvatarURL:   new("https://example.com/avatar.png"),
		Version:     7,
	}, toUserModel(user))
}

func TestToCardgroupModel_FullMapping(t *testing.T) {
	t.Parallel()

	updated := time.Date(2026, 6, 13, 1, 2, 3, 0, time.UTC)
	group := &domain.Cardgroup{
		ID:        "cg-2",
		Name:      "World Capitals",
		OwnerID:   "u-3",
		CreatedAt: updated.Add(-time.Hour),
		UpdatedAt: updated,
	}

	assert.Equal(t, &model.Cardgroup{
		ID:        "cg-2",
		Name:      "World Capitals",
		UpdatedAt: updated,
	}, toCardgroupModel(group))
}

func TestToMasterCardModel_FullMapping(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 6, 13, 1, 2, 3, 0, time.UTC)
	updated := created.Add(time.Hour)
	card := &domain.MasterCard{
		ID:                "mc-4",
		MasterCardgroupID: "m-6",
		CardFace:          domain.CardFace{Front: "Capital of Norway", Back: "Oslo"},
		Position:          9,
		CreatedAt:         created,
		UpdatedAt:         updated,
	}

	assert.Equal(t, &model.MasterCard{
		ID:                "mc-4",
		MasterCardgroupID: "m-6",
		Front:             "Capital of Norway",
		Back:              "Oslo",
		Position:          9,
		CreatedAt:         created,
		UpdatedAt:         updated,
	}, toMasterCardModel(card))
}

func TestToCardImportValidationResultModel_FullMapping(t *testing.T) {
	t.Parallel()

	out := usecase.ValidateCardImportOutcome{
		Valid: true,
		ParsedCards: []usecase.ParsedCard{
			{Front: "Capital of Spain", Back: "Madrid", Line: 2},
			{Front: "Capital of Italy", Back: "Rome", Line: 4},
		},
		Errors: []usecase.CardImportError{
			{Line: 3, Message: "Missing back", Kind: usecase.CardImportErrKindFrontOnly},
			{Line: 5, Message: "Missing front", Kind: usecase.CardImportErrKindBackOnly},
		},
	}

	got, err := toCardImportValidationResultModel(out)
	require.NoError(t, err)
	assert.Equal(t, &model.CardImportValidationResult{
		Valid: true,
		ParsedCards: []*model.ParsedCard{
			{Front: "Capital of Spain", Back: "Madrid", Line: 2},
			{Front: "Capital of Italy", Back: "Rome", Line: 4},
		},
		Errors: []*model.CardImportError{
			{Line: 3, Message: "Missing back", Kind: model.CardImportErrorKindFrontOnly},
			{Line: 5, Message: "Missing front", Kind: model.CardImportErrorKindBackOnly},
		},
	}, got)
}
