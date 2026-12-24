package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/usecase"
)

type stubMasterCatalogUC struct {
	gotInput usecase.MasterCatalogConnectionInput
	out      *usecase.Connection[*usecase.MasterCatalogItem]

	adminOut     *usecase.Connection[*usecase.MasterCatalogItem]
	adminMaster  *usecase.MasterWithCount
	createOut    usecase.CreateMasterOutcome
	updateOut    usecase.UpdateMasterOutcome
	publishOut   usecase.PublishMasterOutcome
	unpublishRes *usecase.MasterWithCount

	importOut usecase.ImportMasterOutcome
	gotImport string

	mergeInput usecase.MergeMasterInput
	mergeOut   usecase.MergeMasterOutcome

	previewOut usecase.PreviewMergeOutcome

	seedOut []*domain.Cardgroup

	gotFindPublishedID string
	findPublishedRes   *usecase.MasterWithCount
}

func (s *stubMasterCatalogUC) ListPublishedConnection(
	_ context.Context, in usecase.MasterCatalogConnectionInput,
) (*usecase.Connection[*usecase.MasterCatalogItem], error) {
	s.gotInput = in
	return s.out, nil
}

func (s *stubMasterCatalogUC) FindPublishedMaster(_ context.Context, id string) (*usecase.MasterWithCount, error) {
	s.gotFindPublishedID = id
	return s.findPublishedRes, nil
}

func (s *stubMasterCatalogUC) ListAdminConnection(_ context.Context, _ usecase.MasterCatalogConnectionInput) (*usecase.Connection[*usecase.MasterCatalogItem], error) {
	return s.adminOut, nil
}

func (s *stubMasterCatalogUC) AdminMaster(_ context.Context, _ string) (*usecase.MasterWithCount, error) {
	return s.adminMaster, nil
}

func (s *stubMasterCatalogUC) CreateMaster(_ context.Context, _ usecase.CreateMasterInput) (usecase.CreateMasterOutcome, error) {
	return s.createOut, nil
}

func (s *stubMasterCatalogUC) UpdateMaster(_ context.Context, _ string, _ usecase.UpdateMasterInput) (usecase.UpdateMasterOutcome, error) {
	return s.updateOut, nil
}

func (s *stubMasterCatalogUC) PublishMaster(_ context.Context, _ string) (usecase.PublishMasterOutcome, error) {
	return s.publishOut, nil
}

func (s *stubMasterCatalogUC) UnpublishMaster(_ context.Context, _ string) (*usecase.MasterWithCount, error) {
	return s.unpublishRes, nil
}

func (s *stubMasterCatalogUC) DeleteMaster(_ context.Context, _ string) error { return nil }

func (s *stubMasterCatalogUC) ImportMaster(_ context.Context, masterID string) (usecase.ImportMasterOutcome, error) {
	s.gotImport = masterID
	return s.importOut, nil
}

func (s *stubMasterCatalogUC) SeedDefaultStarters(_ context.Context) ([]*domain.Cardgroup, error) {
	return s.seedOut, nil
}

func (s *stubMasterCatalogUC) MergeMaster(_ context.Context, in usecase.MergeMasterInput) (usecase.MergeMasterOutcome, error) {
	s.mergeInput = in
	return s.mergeOut, nil
}

func (s *stubMasterCatalogUC) PreviewMergeMaster(_ context.Context, in usecase.MergeMasterInput) (usecase.PreviewMergeOutcome, error) {
	s.mergeInput = in
	return s.previewOut, nil
}

func TestQueryResolver_MasterCatalog_Success(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{
		out: &usecase.Connection[*usecase.MasterCatalogItem]{
			Items: []*usecase.MasterCatalogItem{
				{Cardgroup: &domain.MasterCardgroup{ID: "x", Name: domain.CardgroupName("X"), Status: domain.MasterStatusPublished}, CardCount: 5},
			},
			CountTotal: fixedTotal(1),
			StartCur:   "x",
			EndCur:     "x",
		},
	}
	qr := &queryResolver{&Resolver{MasterCatalogUC: stub}}

	first := 10
	afterCur := cursor.EncodeV2(cursor.Payload{ID: "after-id", OrderBy: "sort_order", Direction: "ASC", OrderKey: "7"})
	conn, err := qr.MasterCatalog(context.Background(), &first, &afterCur, nil)
	require.NoError(t, err)
	require.Len(t, conn.Edges, 1)
	assert.Equal(t, "x", conn.Edges[0].Node.ID)
	assert.Equal(t, 5, conn.Edges[0].Node.CardCount)
	assert.Equal(t, 1, mustResolveTotal(t, conn.CountTotal))

	require.NotNil(t, stub.gotInput.First)
	assert.Equal(t, 10, *stub.gotInput.First)
	assert.Equal(t, &usecase.PageCursor{ID: "after-id", HasOrdering: true, Ordering: usecase.PageOrdering{OrderBy: "sort_order", Direction: "ASC"}, OrderKey: "7"}, stub.gotInput.After)
}

func TestQueryResolver_MasterCardgroup_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{findPublishedRes: &usecase.MasterWithCount{
		Master: &domain.MasterCardgroup{
			ID:      "m1",
			Name:    domain.CardgroupName("Deck"),
			Status:  domain.MasterStatusPublished,
			Version: 1,
		},
		CardCount: 7,
	}}
	qr := &queryResolver{&Resolver{MasterCatalogUC: stub}}

	got, err := qr.MasterCardgroup(context.Background(), "m1")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "m1", got.ID)
	assert.Equal(t, model.MasterCardgroupStatusPublished, got.Status)
	assert.Equal(t, 7, got.CardCount)
	assert.Equal(t, "m1", stub.gotFindPublishedID)
}

// Errors must not reveal whether a draft exists.
func TestQueryResolver_MasterCardgroup_NotFoundReturnsNil(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{}
	qr := &queryResolver{&Resolver{MasterCatalogUC: stub}}

	got, err := qr.MasterCardgroup(context.Background(), "missing")
	require.NoError(t, err)
	assert.Nil(t, got)
}
