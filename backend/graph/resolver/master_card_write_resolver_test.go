package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/usecase"
)

func TestAdminCreateMasterCard_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{createOut: usecase.CreateMasterCardOutcome{
		Card: &domain.MasterCard{ID: resolverMasterCardID, MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("front"), Back: domain.CardText("back")}},
	}}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	got, err := mr.AdminCreateMasterCard(context.Background(), model.NewMasterCardInput{MasterCardgroupID: resolverMasterDeckID, Front: "front", Back: "back"})
	require.NoError(t, err)

	assert.Equal(t, resolverMasterDeckID, stub.gotCreateInput.MasterCardgroupID)
	assert.Equal(t, "front", stub.gotCreateInput.Front)
	assert.Equal(t, "back", stub.gotCreateInput.Back)

	succ, ok := got.(model.CreateMasterCardSuccess)
	require.True(t, ok, "want CreateMasterCardSuccess variant, got %T", got)
	require.NotNil(t, succ.MasterCard)
	assert.Equal(t, resolverMasterCardID, succ.MasterCard.ID)
	assert.Equal(t, "front", succ.MasterCard.Front)
}

func TestAdminCreateMasterCard_DuplicateAsData(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{createOut: usecase.CreateMasterCardOutcome{
		Duplicate: &usecase.DuplicateCardInfo{ExistingID: "existing-1", ExistingBack: "old-back"},
	}}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	got, err := mr.AdminCreateMasterCard(context.Background(), model.NewMasterCardInput{MasterCardgroupID: resolverMasterDeckID, Front: "f", Back: "b"})
	require.NoError(t, err)

	dup, ok := got.(model.MasterCardDuplicateFrontError)
	require.True(t, ok, "want MasterCardDuplicateFrontError variant, got %T", got)
	assert.Equal(t, "existing-1", dup.ExistingCardID)
	assert.Equal(t, "old-back", dup.ExistingBack)
	assert.NotEmpty(t, dup.Message)
}

func TestAdminUpdateMasterCard_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{updateOut: usecase.UpdateMasterCardOutcome{
		Card: &domain.MasterCard{ID: resolverMasterCardID, MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("new-front"), Back: domain.CardText("new-back")}},
	}}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	front := "new-front"
	got, err := mr.AdminUpdateMasterCard(context.Background(), resolverMasterCardID, model.UpdateMasterCardInput{Front: &front})
	require.NoError(t, err)
	assert.Equal(t, resolverMasterCardID, stub.gotUpdateID)
	require.NotNil(t, stub.gotUpdateInput.Front)
	assert.Equal(t, "new-front", *stub.gotUpdateInput.Front)

	succ, ok := got.(model.UpdateMasterCardSuccess)
	require.True(t, ok, "want UpdateMasterCardSuccess variant, got %T", got)
	require.NotNil(t, succ.MasterCard)
	assert.Equal(t, "new-front", succ.MasterCard.Front)
}

func TestAdminUpdateMasterCard_ValidationAsData(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{updateOut: usecase.UpdateMasterCardOutcome{
		Validation: usecase.NewInputValidationInfo("front", "front is required"),
	}}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	empty := ""
	got, err := mr.AdminUpdateMasterCard(context.Background(), resolverMasterCardID, model.UpdateMasterCardInput{Front: &empty})
	require.NoError(t, err)

	ve, ok := got.(model.InputValidationError)
	require.True(t, ok, "want InputValidationError variant, got %T", got)
	assert.Equal(t, "front", ve.Field)
	assert.Equal(t, "front is required", ve.Message)
}

func TestAdminDeleteMasterCard_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	ok, err := mr.AdminDeleteMasterCard(context.Background(), resolverMasterCardID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, resolverMasterCardID, stub.gotDeleteID)
}

func TestAdminDeleteMasterCards_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{bulkCount: 3}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	n, err := mr.AdminDeleteMasterCards(context.Background(), []string{"a", "b", "c"})
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Equal(t, []string{"a", "b", "c"}, stub.gotBulkIDs)
}

func TestAdminImportMasterCards_AnonymousForwardsEmptyPayload(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}
	_, err := mr.AdminImportMasterCards(t.Context(), model.ImportMasterCardsInput{MasterCardgroupID: resolverMasterDeckID, Payload: "cGF5bG9hZA=="})
	require.NoError(t, err)
	require.Equal(t, resolverMasterDeckID, stub.gotImportInput.MasterCardgroupID)
	require.Equal(t, usecase.ImportText{}, stub.gotImportInput.Payload)
}

func TestAdminImportMasterCards_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{importOut: usecase.ImportMasterCardsOutput{
		Inserted: 2,
		Updated:  1,
		Errors: []usecase.CardImportError{
			{Line: 3, Message: "lone front", Kind: usecase.CardImportErrKindFrontOnly, Snippet: "Lone"},
		},
	}}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}

	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{Sub: "admin"})
	payload, err := mr.AdminImportMasterCards(ctx, model.ImportMasterCardsInput{MasterCardgroupID: resolverMasterDeckID, Payload: "cGF5bG9hZA=="})
	require.NoError(t, err)
	require.NotNil(t, payload)
	assert.Equal(t, resolverMasterDeckID, stub.gotImportInput.MasterCardgroupID)
	assert.Equal(t, usecase.ImportText{Text: "payload"}, stub.gotImportInput.Payload)
	assert.Equal(t, 2, payload.Inserted)
	assert.Equal(t, 1, payload.Updated)
	require.Len(t, payload.Errors, 1)
	assert.Equal(t, 3, payload.Errors[0].Line)
	assert.Equal(t, model.CardImportErrorKindFrontOnly, payload.Errors[0].Kind)
}

func TestAdminImportMasterCards_ForwardsMalformedPayload(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{}
	mr := &mutationResolver{&Resolver{MasterCardUC: stub}}
	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{Sub: "admin"})
	_, err := mr.AdminImportMasterCards(ctx, model.ImportMasterCardsInput{MasterCardgroupID: resolverMasterDeckID, Payload: "not base64!"})
	require.NoError(t, err)
	require.Equal(t, usecase.ImportText{Malformed: true}, stub.gotImportInput.Payload)
}
