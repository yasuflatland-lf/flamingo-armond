package resolver

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/usecase"
)

const resolverMasterDeckID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
const resolverMasterCardID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

type stubMasterCardUC struct {
	gotListInput usecase.MasterCardConnectionInput
	listOut      *usecase.Connection[*domain.MasterCard]

	gotPublicListInput usecase.MasterCardConnectionInput
	publicListOut      *usecase.Connection[*domain.MasterCard]

	gotCreateInput usecase.CreateMasterCardInput
	createOut      usecase.CreateMasterCardOutcome

	gotUpdateID    string
	gotUpdateInput usecase.UpdateMasterCardInput
	updateOut      usecase.UpdateMasterCardOutcome

	gotDeleteID string

	gotBulkIDs []string
	bulkCount  int64

	gotImportInput usecase.ImportMasterCardsInput
	importOut      usecase.ImportMasterCardsOutput
}

func (s *stubMasterCardUC) ListMasterCards(_ context.Context, in usecase.MasterCardConnectionInput) (*usecase.Connection[*domain.MasterCard], error) {
	s.gotListInput = in
	return s.listOut, nil
}

func (s *stubMasterCardUC) ListPublicMasterCards(_ context.Context, in usecase.MasterCardConnectionInput) (*usecase.Connection[*domain.MasterCard], error) {
	s.gotPublicListInput = in
	return s.publicListOut, nil
}

func (s *stubMasterCardUC) CreateMasterCard(_ context.Context, in usecase.CreateMasterCardInput) (usecase.CreateMasterCardOutcome, error) {
	s.gotCreateInput = in
	return s.createOut, nil
}

func (s *stubMasterCardUC) UpdateMasterCard(_ context.Context, id string, in usecase.UpdateMasterCardInput) (usecase.UpdateMasterCardOutcome, error) {
	s.gotUpdateID = id
	s.gotUpdateInput = in
	return s.updateOut, nil
}

func (s *stubMasterCardUC) DeleteMasterCard(_ context.Context, id string) error {
	s.gotDeleteID = id
	return nil
}

func (s *stubMasterCardUC) DeleteMasterCards(_ context.Context, ids []string) (int64, error) {
	s.gotBulkIDs = ids
	return s.bulkCount, nil
}

func (s *stubMasterCardUC) ImportMasterCards(_ context.Context, in usecase.ImportMasterCardsInput) (usecase.ImportMasterCardsOutput, error) {
	s.gotImportInput = in
	return s.importOut, nil
}

func TestAdminMaster_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCatalogUC{adminMaster: &usecase.MasterWithCount{
		Master: &domain.MasterCardgroup{
			ID:      resolverMasterDeckID,
			Name:    domain.CardgroupName("Deck"),
			Status:  domain.MasterStatusDraft,
			Version: 1,
		},
		CardCount: 5,
	}}
	qr := &queryResolver{&Resolver{MasterCatalogAdminUC: stub}}

	got, err := qr.AdminMaster(context.Background(), resolverMasterDeckID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, resolverMasterDeckID, got.ID)
	assert.Equal(t, model.MasterCardgroupStatusDraft, got.Status)
	assert.Equal(t, 5, got.CardCount)
}

func TestAdminMasterCardsConnection_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{listOut: &usecase.Connection[*domain.MasterCard]{
		Items: []*domain.MasterCard{
			{ID: "c1", MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("front"), Back: domain.CardText("back")}, Position: 1},
			{ID: "c2", MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("f2"), Back: domain.CardText("b2")}, Position: 2},
		},
		CountTotal: fixedTotal(2),
		HasNext:    true,
		HasPrev:    false,
		StartCur:   "c1",
		EndCur:     "c2",
	}}
	qr := &queryResolver{&Resolver{MasterCardUC: stub}}

	conn, err := qr.AdminMasterCardsConnection(context.Background(), resolverMasterDeckID, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, conn)

	assert.Equal(t, resolverMasterDeckID, stub.gotListInput.MasterCardgroupID)

	require.Len(t, conn.Edges, 2)
	assert.Equal(t, 2, mustResolveTotal(t, conn.CountTotal))
	assert.Equal(t, "c1", conn.Edges[0].Node.ID)
	assert.Equal(t, "front", conn.Edges[0].Node.Front)
	assert.Equal(t, "back", conn.Edges[0].Node.Back)
	assert.Equal(t, 1, conn.Edges[0].Node.Position)
	assert.Equal(t, resolverMasterDeckID, conn.Edges[0].Node.MasterCardgroupID)
	require.NotNil(t, conn.PageInfo)
	assert.True(t, conn.PageInfo.HasNextPage)
	assert.False(t, conn.PageInfo.HasPreviousPage)
}

func TestAdminMasterCardsConnection_TranslatesNonNilInputs(t *testing.T) {
	t.Parallel()

	first := 5
	afterCur := cursor.EncodeV2(cursor.Payload{ID: "after-id", OrderBy: "position", Direction: "ASC", OrderKey: "3"})
	search := "foo"

	stub := &stubMasterCardUC{listOut: &usecase.Connection[*domain.MasterCard]{}}
	qr := &queryResolver{&Resolver{MasterCardUC: stub}}

	_, err := qr.AdminMasterCardsConnection(
		context.Background(),
		resolverMasterDeckID,
		&first,
		&afterCur,
		&search,
	)
	require.NoError(t, err)

	in := stub.gotListInput
	assert.Equal(t, resolverMasterDeckID, in.MasterCardgroupID, "MasterCardgroupID must pass through")

	require.NotNil(t, in.Search, "Search must be non-nil when provided")
	assert.Equal(t, "foo", *in.Search, "Search must pass through unchanged")

	require.NotNil(t, in.First, "First must be non-nil when provided")
	assert.Equal(t, 5, *in.First, "First must pass through as-is")

	require.NotNil(t, in.After, "After must be non-nil when provided")
	assert.Equal(t, &usecase.PageCursor{ID: "after-id", HasOrdering: true, Ordering: usecase.PageOrdering{OrderBy: "position", Direction: "ASC"}, OrderKey: "3"}, in.After)
}

// An ID-only cursor would move if a batch import changed the card's position.
func TestAdminMasterCardsConnection_CursorRoundTrip(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCardUC{listOut: &usecase.Connection[*domain.MasterCard]{
		Items: []*domain.MasterCard{
			{ID: "first-id", MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("F"), Back: domain.CardText("B")}, Position: 1},
			{ID: "last-id", MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("F2"), Back: domain.CardText("B2")}, Position: 2},
		},
		CountTotal: fixedTotal(2),
		HasNext:    false,
		HasPrev:    false,
		StartCur:   "first-id",
		EndCur:     "last-id",
		Ordering:   usecase.PageOrdering{OrderBy: "position", Direction: "ASC"},
		OrderKeys:  map[string]string{"first-id": "1", "last-id": "2"},
	}}
	qr := &queryResolver{&Resolver{MasterCardUC: stub}}

	conn, err := qr.AdminMasterCardsConnection(context.Background(), resolverMasterDeckID, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Len(t, conn.Edges, 2)

	require.NotNil(t, conn.PageInfo.StartCursor)
	startDecoded, decErr := cursor.Decode(*conn.PageInfo.StartCursor)
	require.NoError(t, decErr, "StartCursor must be a valid cursor envelope")
	assert.Equal(t, "first-id", startDecoded.ID, "StartCursor must decode to raw ID — double-encode would produce a wrong value")

	require.NotNil(t, conn.PageInfo.EndCursor)
	endDecoded, decErr := cursor.Decode(*conn.PageInfo.EndCursor)
	require.NoError(t, decErr, "EndCursor must be a valid cursor envelope")
	assert.Equal(t, "last-id", endDecoded.ID, "EndCursor must decode to raw ID")

	assert.Equal(t, conn.Edges[0].Cursor, *conn.PageInfo.StartCursor)
	assert.Equal(t, conn.Edges[1].Cursor, *conn.PageInfo.EndCursor)

	wantKeys := []string{"1", "2"}
	for i, edge := range conn.Edges {
		assert.True(t, strings.HasPrefix(edge.Cursor, "v2:"),
			"edges[%d].Cursor should start with \"v2:\", got %q", i, edge.Cursor)
		decoded, decErr := cursor.Decode(edge.Cursor)
		require.NoError(t, decErr, "edge.Cursor for node %s must be a valid cursor envelope", edge.Node.ID)
		assert.Equal(t, cursor.Payload{
			ID:          edge.Node.ID,
			HasOrdering: true,
			OrderBy:     "position",
			Direction:   "ASC",
			OrderKey:    wantKeys[i],
		}, decoded, "edges[%d].Cursor must carry the captured ordering key", i)
	}
}

func TestMasterCardsConnection_Success(t *testing.T) {
	t.Parallel()
	stub := &stubMasterCardUC{publicListOut: &usecase.Connection[*domain.MasterCard]{
		Items: []*domain.MasterCard{
			{ID: "c1", MasterCardgroupID: resolverMasterDeckID, CardFace: domain.CardFace{Front: domain.CardText("front"), Back: domain.CardText("back")}, Position: 1},
		},
		CountTotal: fixedTotal(1),
		StartCur:   "c1",
		EndCur:     "c1",
	}}
	qr := &queryResolver{&Resolver{MasterCardUC: stub}}

	conn, err := qr.MasterCardsConnection(context.Background(), resolverMasterDeckID, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, conn)

	assert.Equal(t, "", stub.gotListInput.MasterCardgroupID, "admin ListMasterCards must not be called")
	assert.Equal(t, resolverMasterDeckID, stub.gotPublicListInput.MasterCardgroupID)

	require.Len(t, conn.Edges, 1)
	assert.Equal(t, 1, mustResolveTotal(t, conn.CountTotal))
	assert.Equal(t, "c1", conn.Edges[0].Node.ID)
	assert.Equal(t, "front", conn.Edges[0].Node.Front)
	assert.Equal(t, resolverMasterDeckID, conn.Edges[0].Node.MasterCardgroupID)
}
