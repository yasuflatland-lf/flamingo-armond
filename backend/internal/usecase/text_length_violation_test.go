package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

func TestTranslateTextLengthViolation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		err       error
		wantField string
	}{
		{
			name:      "front violation becomes a validation error on front",
			err:       &repository.TextLengthViolationError{Constraint: "cards_front_length", Field: "front"},
			wantField: "front",
		},
		{
			name:      "back violation becomes a validation error on back",
			err:       &repository.TextLengthViolationError{Constraint: "cards_back_length", Field: "back"},
			wantField: "back",
		},
		{
			name:      "name violation becomes a validation error on name",
			err:       &repository.TextLengthViolationError{Constraint: "master_cardgroups_name_length", Field: "name"},
			wantField: "name",
		},
		{
			name:      "eris-wrapped violation is still translated",
			err:       eris.Wrap(&repository.TextLengthViolationError{Constraint: "cards_back_length", Field: "back"}, "repository: card: create"),
			wantField: "back",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := translateTextLengthViolation(tt.err)
			require.NotNil(t, got)

			var ve *ucerr.ValidationError
			require.True(t, errors.As(got, &ve))
			assert.Equal(t, tt.wantField, ve.Field)
			assert.Contains(t, ve.Message, "too long")
		})
	}
}

func TestTranslateTextLengthViolation_PassesThroughUnrelatedErrors(t *testing.T) {
	t.Parallel()

	assert.Nil(t, translateTextLengthViolation(errors.New("connection reset")))
	assert.Nil(t, translateTextLengthViolation(repository.ErrNotFound))
	assert.Nil(t, translateTextLengthViolation(repository.ErrCardDuplicateFront))
}

func TestCardgroupUsecase_Create_TextLengthViolation_SurfacesAsValidationOutcome(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{
		createErr: eris.Wrap(
			&repository.TextLengthViolationError{Constraint: "cardgroups_name_length", Field: "name"},
			"repository: cardgroup: create",
		),
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	require.NoError(t, err)
	require.Nil(t, outcome.Cardgroup)
	require.NotNil(t, outcome.Validation)
	assert.Equal(t, "name", outcome.Validation.Field)
	assert.Contains(t, outcome.Validation.Message, "too long")
}

func TestCopyMasterToUser_TextLengthViolation_BecomesValidationError(t *testing.T) {
	t.Parallel()

	const masterID = "m-textlen"
	newDeps := func() (*fakeMasterCGRepo, *fakeMasterCardRepo) {
		return &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{
			masterID: masterCG(masterID, "Deck"),
		}}, &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			masterID: {masterCard("mc1", masterID, "f1", "b1", 0)},
		}}
	}

	t.Run("cardgroup name violation from CreateTx", func(t *testing.T) {
		t.Parallel()
		cg, card := newDeps()
		userCG := &fakeUserCG{createErr: &repository.TextLengthViolationError{
			Constraint: "cardgroups_name_length",
			Field:      "name",
		}}
		uc, _ := newSeedUsecase(t, cg, card, &fakeUserCardRepo{}, userCG)

		copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-textlen")
		got := copyRes.Cardgroup
		assert.Nil(t, got)
		assertValidationError(t, err, "name", "name is too long")
	})

	t.Run("card body violation from UpsertManyTx", func(t *testing.T) {
		t.Parallel()
		cg, card := newDeps()
		user := &fakeUserCardRepo{upsertErr: &repository.TextLengthViolationError{
			Constraint: "cards_back_length",
			Field:      "back",
		}}
		uc, _ := newSeedUsecase(t, cg, card, user, &fakeUserCG{})

		copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-textlen-2")
		got := copyRes.Cardgroup
		assert.Nil(t, got)
		assertValidationError(t, err, "back", "back is too long")
	})
}

func TestCardImportUsecase_TextLengthViolation_BecomesValidationError(t *testing.T) {
	t.Parallel()

	payload := buildPayload(t, [][2]string{{"apple", jpRunes(3)}})
	repo := &mockDictCardRepo{returnErr: &repository.TextLengthViolationError{
		Constraint: "cards_back_length",
		Field:      "back",
	}}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: "cg-target",
		Payload:     payload,
	})

	assertValidationError(t, err, "back", "back is too long")
	if repo.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertManyKeepPositionTx call, got %d", repo.upsertCalls)
	}
}

func TestCardgroupUsecase_Update_TextLengthViolation_SurfacesAsValidationOutcome(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"},
		updateErr: eris.Wrap(
			&repository.TextLengthViolationError{Constraint: "cardgroups_name_length", Field: "name"},
			"repository: cardgroup: update",
		),
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: ptr("New Name")})

	require.NoError(t, err)
	require.Nil(t, outcome.Cardgroup)
	require.NotNil(t, outcome.Validation)
	assert.Equal(t, "name", outcome.Validation.Field)
	assert.Contains(t, outcome.Validation.Message, "too long")
}
