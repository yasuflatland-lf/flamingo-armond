package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/domain"
	"backend/internal/usecase"
)

func TestAdminCreateMasterCardgroup_SuccessVariant(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{createOut: usecase.CreateMasterOutcome{
		Master: &domain.MasterCardgroup{
			ID:      resolverMasterDeckID,
			Name:    domain.CardgroupName("Deck"),
			Status:  domain.MasterStatusDraft,
			Version: 1,
		},
	}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := mr.AdminCreateMasterCardgroup(context.Background(), model.CreateMasterCardgroupInput{Name: "Deck"})
	require.NoError(t, err)
	success, ok := got.(model.CreateMasterCardgroupSuccess)
	require.True(t, ok, "want CreateMasterCardgroupSuccess, got %T", got)
	require.NotNil(t, success.Master)
	assert.Equal(t, resolverMasterDeckID, success.Master.ID)
	assert.Equal(t, 0, success.Master.CardCount)
	assert.Equal(t, model.MasterCardgroupStatusDraft, success.Master.Status)
}

func TestAdminCreateMasterCardgroup_ValidationVariant(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{createOut: usecase.CreateMasterOutcome{
		Validation: usecase.NewInputValidationInfo("name", "name is required"),
	}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := mr.AdminCreateMasterCardgroup(context.Background(), model.CreateMasterCardgroupInput{Name: ""})
	require.NoError(t, err)
	ve, ok := got.(model.InputValidationError)
	require.True(t, ok, "want InputValidationError, got %T", got)
	assert.Equal(t, "name", ve.Field)
	assert.Equal(t, "name is required", ve.Message)
}

func TestAdminUpdateMasterCardgroup_SuccessVariant(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{updateOut: usecase.UpdateMasterOutcome{
		Master: &domain.MasterCardgroup{
			ID:      resolverMasterDeckID,
			Name:    domain.CardgroupName("Deck"),
			Status:  domain.MasterStatusDraft,
			Version: 2,
		},
		CardCount: 7,
	}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	name := "Deck"
	got, err := mr.AdminUpdateMasterCardgroup(context.Background(), resolverMasterDeckID, model.UpdateMasterCardgroupInput{Name: &name})
	require.NoError(t, err)
	success, ok := got.(model.UpdateMasterCardgroupSuccess)
	require.True(t, ok, "want UpdateMasterCardgroupSuccess, got %T", got)
	require.NotNil(t, success.Master)
	assert.Equal(t, resolverMasterDeckID, success.Master.ID)
	assert.Equal(t, 7, success.Master.CardCount)
}

func TestAdminUpdateMasterCardgroup_ValidationVariant(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{updateOut: usecase.UpdateMasterOutcome{
		Validation: usecase.NewInputValidationInfo("name", "name is required"),
	}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := mr.AdminUpdateMasterCardgroup(context.Background(), resolverMasterDeckID, model.UpdateMasterCardgroupInput{})
	require.NoError(t, err)
	ve, ok := got.(model.InputValidationError)
	require.True(t, ok, "want InputValidationError, got %T", got)
	assert.Equal(t, "name", ve.Field)
	assert.Equal(t, "name is required", ve.Message)
}

func TestAdminPublishMasterCardgroup_EmptyVariant(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{publishOut: usecase.PublishMasterOutcome{EmptyMaster: true}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := mr.AdminPublishMasterCardgroup(context.Background(), resolverMasterDeckID)
	require.NoError(t, err)
	_, ok := got.(model.MasterCardgroupEmptyError)
	require.True(t, ok, "want MasterCardgroupEmptyError, got %T", got)
}

func TestAdminPublishMasterCardgroup_SuccessVariant(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{publishOut: usecase.PublishMasterOutcome{
		Master: &domain.MasterCardgroup{
			ID:      resolverMasterDeckID,
			Name:    domain.CardgroupName("Deck"),
			Status:  domain.MasterStatusPublished,
			Version: 2,
		},
		CardCount: 3,
	}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := mr.AdminPublishMasterCardgroup(context.Background(), resolverMasterDeckID)
	require.NoError(t, err)
	success, ok := got.(model.PublishMasterCardgroupSuccess)
	require.True(t, ok, "want PublishMasterCardgroupSuccess, got %T", got)
	require.NotNil(t, success.Master)
	assert.Equal(t, model.MasterCardgroupStatusPublished, success.Master.Status)
	assert.Equal(t, 3, success.Master.CardCount)
}

func TestAdminUnpublishMasterCardgroup_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{unpublishRes: &usecase.MasterWithCount{
		Master: &domain.MasterCardgroup{
			ID:      resolverMasterDeckID,
			Name:    domain.CardgroupName("Deck"),
			Status:  domain.MasterStatusDraft,
			Version: 2,
		},
		CardCount: 4,
	}}
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := mr.AdminUnpublishMasterCardgroup(context.Background(), resolverMasterDeckID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, resolverMasterDeckID, got.ID)
	assert.Equal(t, model.MasterCardgroupStatusDraft, got.Status)
	assert.Equal(t, 4, got.CardCount)
}

func TestAdminDeleteMasterCardgroup_Success(t *testing.T) {
	t.Parallel()
	mr := &mutationResolver{&Resolver{MasterCatalogAdminUC: &stubMasterCatalogUC{}}}

	ok, err := mr.AdminDeleteMasterCardgroup(context.Background(), resolverMasterDeckID)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestAdminMasters_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{adminOut: &usecase.Connection[*usecase.MasterCatalogItem]{
		Items: []*usecase.MasterCatalogItem{
			{Cardgroup: &domain.MasterCardgroup{ID: resolverMasterDeckID, Name: domain.CardgroupName("Draft"), Status: domain.MasterStatusDraft}, CardCount: 0},
		},
		CountTotal: fixedTotal(1),
		StartCur:   resolverMasterDeckID,
		EndCur:     resolverMasterDeckID,
	}}
	qr := &queryResolver{&Resolver{MasterCatalogAdminUC: stub}}

	conn, err := qr.AdminMasters(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, conn.Edges, 1)
	assert.Equal(t, resolverMasterDeckID, conn.Edges[0].Node.ID)
	assert.Equal(t, 1, mustResolveTotal(t, conn.CountTotal))
}
