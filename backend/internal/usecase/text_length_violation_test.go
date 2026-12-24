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

	outcome, err := uc.Create(authedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	require.NoError(t, err)
	require.Nil(t, outcome.Cardgroup)
	require.NotNil(t, outcome.Validation)
	assert.Equal(t, "name", outcome.Validation.Field)
	assert.Contains(t, outcome.Validation.Message, "too long")
}

func TestMasterCardUsecase_Create_TextLengthViolation_BecomesValidationError(t *testing.T) {
	t.Parallel()

	mc := &mockMasterCardWriteRepo{createErr: &repository.TextLengthViolationError{
		Constraint: "master_cards_back_length",
		Field:      "back",
	}}
	uc := newMasterCardWriteUC(t, mc, true)

	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "hello", Back: "world"})
	assertValidationError(t, err, "back", "back is too long")
}

func TestMasterCatalog_CreateMaster_TextLengthViolation_SurfacesAsValidationOutcome(t *testing.T) {
	t.Parallel()

	repo := &mockMasterCatalogRepository{createErr: &repository.TextLengthViolationError{Constraint: "master_cardgroups_name_length", Field: "name"}}
	uc := NewMasterCatalogAdminUsecase(nil, repo, newTestAdminGate(true))

	out, err := uc.CreateMaster(authedCtx("admin1"), CreateMasterInput{Name: "My Deck"})
	require.NoError(t, err)
	require.NotNil(t, out.Validation)
	require.Equal(t, "name", out.Validation.Field)
	require.Equal(t, "name is too long", out.Validation.Message)
}

func TestMasterCatalog_UpdateMaster_TextLengthViolation_SurfacesAsValidationOutcome(t *testing.T) {
	t.Parallel()

	repo := &mockMasterCatalogRepository{
		updateFn: func(domain.MasterCardgroupID, repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
			return nil, &repository.TextLengthViolationError{Constraint: "master_cardgroups_name_length", Field: "name"}
		},
	}
	uc := NewMasterCatalogAdminUsecase(nil, repo, newTestAdminGate(true))

	name := "Updated"
	out, err := uc.UpdateMaster(authedCtx("admin1"), masterTestDeckID, UpdateMasterInput{Name: &name})
	require.NoError(t, err)
	require.NotNil(t, out.Validation)
	require.Equal(t, "name", out.Validation.Field)
	require.Equal(t, "name is too long", out.Validation.Message)
}

func TestMergeMasterIntoCardgroup_TextLengthViolation_BecomesValidationError(t *testing.T) {
	t.Parallel()

	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
	}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		&fakeUserCardRepo{upsertErr: &repository.TextLengthViolationError{Constraint: "cards_back_length", Field: "back"}},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	assertValidationError(t, err, "back", "back is too long")
}

func TestSeedForNewUser_TextLengthViolation_BecomesValidationError(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID:     map[string]*domain.MasterCardgroup{"m1": masterCG("m1", "Deck One")},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{"m1": {masterCard("a1", "m1", "f", "b", 0)}}}
	userCG := &fakeUserCG{createErr: &repository.TextLengthViolationError{
		Constraint: "cardgroups_name_length",
		Field:      "name",
	}}
	uc, _ := newSeedUsecase(t, cg, card, &fakeUserCardRepo{}, userCG)

	_, err := uc.SeedForNewUser(context.Background(), "new-user")
	assertValidationError(t, err, "name", "name is too long")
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

	payload := ImportText{Text: "apple " + jpRunes(3) + "\n"}
	repo := &mockDictCardRepo{returnErr: &repository.TextLengthViolationError{
		Constraint: "cards_back_length",
		Field:      "back",
	}}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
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
		findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "user-1", Name: "Original"},
		updateErr: eris.Wrap(
			&repository.TextLengthViolationError{Constraint: "cardgroups_name_length", Field: "name"},
			"repository: cardgroup: update",
		),
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Update(authedCtx("user-1"), testCardgroupID, UpdateCardgroupInput{Name: ptr("New Name")})

	require.NoError(t, err)
	require.Nil(t, outcome.Cardgroup)
	require.NotNil(t, outcome.Validation)
	assert.Equal(t, "name", outcome.Validation.Field)
	assert.Contains(t, outcome.Validation.Message, "too long")
}
