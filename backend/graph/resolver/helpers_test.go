package resolver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/graph-gophers/dataloader/v7"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/graph/model"
	"backend/internal/auth"
	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/gqlerr"
	"backend/internal/gqlerr/gqlerrtest"
	"backend/internal/loader"
	"backend/internal/usecase"
)

// The schema declares User.roles as [Role!]!, so nil entries are invalid.
func TestToRoleModels_FiltersNil(t *testing.T) {
	t.Parallel()

	validRole := &domain.Role{ID: "r1", Name: "admin"}
	roles := []*domain.Role{nil, validRole, nil}

	result := toRoleModels(context.Background(), roles)

	assert.Len(t, result, 1)
	if len(result) > 0 {
		assert.Equal(t, "r1", result[0].ID)
		assert.Equal(t, "admin", result[0].Name)
	}
}

// Cards use v2 so all four ordered connections can share one encoder.
func TestToCardConnectionModel_Cursors(t *testing.T) {
	t.Parallel()

	c1 := &domain.Card{ID: "c1", CardFace: domain.CardFace{Front: "Q1", Back: "A1"}, CardgroupID: domain.CardgroupID("cg1")}
	c2 := &domain.Card{ID: "c2", CardFace: domain.CardFace{Front: "Q2", Back: "A2"}, CardgroupID: domain.CardgroupID("cg1")}
	out := &usecase.Connection[*domain.Card]{
		Items:      []*domain.Card{c1, c2},
		CountTotal: fixedTotal(2),
		StartCur:   "c1",
		EndCur:     "c2",
		HasNext:    true,
		HasPrev:    false,
		Ordering:   usecase.PageOrdering{OrderBy: "created_at,position", Direction: "DESC,ASC,ASC"},
		OrderKeys:  map[string]string{"c1": "2026-07-20T01:02:03.123456Z,4", "c2": "2026-07-20T01:02:03.123456Z,5"},
	}

	conn := toCardConnectionModel(context.Background(), out)

	assert.Len(t, conn.Edges, 2)
	assert.Equal(t, 2, mustResolveTotal(t, conn.CountTotal))
	for i, edge := range conn.Edges {
		assert.True(t, strings.HasPrefix(edge.Cursor, "v2:"),
			"edges[%d].Cursor should start with \"v2:\", got %q", i, edge.Cursor)
		decoded, err := cursor.Decode(edge.Cursor)
		require.NoError(t, err)
		assert.Equal(t, cursor.Payload{
			ID:          edge.Node.ID,
			HasOrdering: true,
			OrderBy:     "created_at,position",
			Direction:   "DESC,ASC,ASC",
			OrderKey:    out.OrderKeys[edge.Node.ID],
		}, decoded, "edges[%d].Cursor must carry the batch ordering key", i)
	}
	require.NotNil(t, conn.PageInfo.StartCursor)
	require.NotNil(t, conn.PageInfo.EndCursor)
	assert.Equal(t, conn.Edges[0].Cursor, *conn.PageInfo.StartCursor)
	assert.Equal(t, conn.Edges[1].Cursor, *conn.PageInfo.EndCursor)
}

// Editing updated_at would move the page boundary with an ID-only cursor.
func TestToCardgroupConnectionModel_Cursors(t *testing.T) {
	t.Parallel()

	cg1 := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), Name: "Alpha", OwnerID: "u1"}
	cg2 := &domain.Cardgroup{ID: domain.CardgroupID("cg2"), Name: "Beta", OwnerID: "u1"}
	out := &usecase.Connection[*domain.Cardgroup]{
		Items:    []*domain.Cardgroup{cg1, cg2},
		StartCur: "cg1",
		EndCur:   "cg2",
		HasNext:  true,
		HasPrev:  false,
		Ordering: usecase.PageOrdering{OrderBy: "updated_at", Direction: "DESC"},
		OrderKeys: map[string]string{
			"cg1": "2026-07-20T01:00:00Z",
			"cg2": "2026-07-20T00:00:00Z",
		},
	}

	conn := toCardgroupConnectionModel(context.Background(), out)

	assert.Len(t, conn.Edges, 2)
	wantKeys := []string{"2026-07-20T01:00:00Z", "2026-07-20T00:00:00Z"}
	for i, edge := range conn.Edges {
		assert.True(t, strings.HasPrefix(edge.Cursor, "v2:"),
			"edges[%d].Cursor should start with \"v2:\", got %q", i, edge.Cursor)
		decoded, err := cursor.Decode(edge.Cursor)
		require.NoError(t, err)
		assert.Equal(t, cursor.Payload{
			ID:          edge.Node.ID,
			HasOrdering: true,
			OrderBy:     "updated_at",
			Direction:   "DESC",
			OrderKey:    wantKeys[i],
		}, decoded, "edges[%d].Cursor must carry the captured ordering key", i)
	}
	require.NotNil(t, conn.PageInfo.StartCursor)
	require.NotNil(t, conn.PageInfo.EndCursor)
	assert.Equal(t, conn.Edges[0].Cursor, *conn.PageInfo.StartCursor)
	assert.Equal(t, conn.Edges[1].Cursor, *conn.PageInfo.EndCursor)
}

func TestToCEFRLevelModel_AllLevels(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in     domain.CEFRLevel
		want   model.CEFRLevel
		wantOK bool
	}{
		{domain.CEFRA1, model.CEFRLevelA1, true},
		{domain.CEFRA2, model.CEFRLevelA2, true},
		{domain.CEFRB1, model.CEFRLevelB1, true},
		{domain.CEFRB2, model.CEFRLevelB2, true},
		{domain.CEFRC1, model.CEFRLevelC1, true},
		{domain.CEFRC2, model.CEFRLevelC2, true},
		{domain.CEFRUnknown, "", false},
	}
	for _, tc := range cases {
		m, ok := toCEFRLevelModel(tc.in)
		require.Equal(t, tc.wantOK, ok, "level %v", tc.in)
		require.Equal(t, tc.want, m, "level %v", tc.in)
	}
}

type roleBatchStub struct {
	roles map[string][]*domain.Role
	err   error
	calls int
}

func (s *roleBatchStub) batch(_ context.Context, keys []string) []*dataloader.Result[[]*domain.Role] {
	s.calls++
	out := make([]*dataloader.Result[[]*domain.Role], len(keys))
	for i, key := range keys {
		if s.err != nil {
			out[i] = &dataloader.Result[[]*domain.Role]{Error: s.err}
			continue
		}
		out[i] = &dataloader.Result[[]*domain.Role]{Data: s.roles[key]}
	}
	return out
}

func loadersWithRoleBatch(stub *roleBatchStub) *loader.Loaders {
	return &loader.Loaders{RoleByUserID: dataloader.NewBatchedLoader(stub.batch)}
}

func TestRequireSelfOrAdmin_SelfSkipsRoleLoad(t *testing.T) {
	t.Parallel()

	stub := &roleBatchStub{}
	ctx := auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: "u-self"})

	got := requireSelfOrAdmin(ctx, loadersWithRoleBatch(stub), "u-self", "resolver: test: admin check")

	assert.Nil(t, got)
	assert.Zero(t, stub.calls, "self path must skip the admin role load")
}

func TestRequireSelfOrAdmin_AdminNonSelfAllowed(t *testing.T) {
	t.Parallel()

	stub := &roleBatchStub{roles: map[string][]*domain.Role{
		"u-admin": {nil, {ID: "r-admin", Name: domain.AdminRoleName}},
	}}
	ctx := auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: "u-admin"})

	got := requireSelfOrAdmin(ctx, loadersWithRoleBatch(stub), "u-target", "resolver: test: admin check")

	assert.Nil(t, got)
}

func TestRequireSelfOrAdmin_NonAdminNonSelfForbidden(t *testing.T) {
	t.Parallel()

	stub := &roleBatchStub{roles: map[string][]*domain.Role{
		"u-caller": {{ID: "r-general", Name: domain.GeneralRoleName}},
	}}
	ctx := auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: "u-caller"})

	got := requireSelfOrAdmin(ctx, loadersWithRoleBatch(stub), "u-target", "resolver: test: admin check")

	require.NotNil(t, got)
	assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeForbidden),
		"want FORBIDDEN wire code, got %v", got)
	assert.Equal(t, "admin only", got.Message)
}

func TestRequireSelfOrAdmin_NilCallerUnauthenticated(t *testing.T) {
	t.Parallel()

	got := requireSelfOrAdmin(context.Background(), loadersWithRoleBatch(&roleBatchStub{}), "u-target", "resolver: test: admin check")

	require.NotNil(t, got)
	assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeUnauthenticated),
		"want UNAUTHENTICATED wire code, got %v", got)
}

func TestRequireSelfOrAdmin_EmptySubUnauthenticated(t *testing.T) {
	t.Parallel()

	stub := &roleBatchStub{}
	ctx := auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: ""})

	got := requireSelfOrAdmin(ctx, loadersWithRoleBatch(stub), "u-target", "resolver: test: admin check")

	require.NotNil(t, got)
	assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeUnauthenticated),
		"want UNAUTHENTICATED wire code, got %v", got)
	assert.Zero(t, stub.calls, "empty subject must skip the admin role load")
}

func TestRequireSelfOrAdmin_RoleLoadFailureInternalWithLabel(t *testing.T) {
	// Keep this test serial because it changes the global slog default.
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	const label = "resolver: shared gate test: admin check"
	stub := &roleBatchStub{err: errors.New("db down")}
	ctx := auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: "u-caller"})

	got := requireSelfOrAdmin(ctx, loadersWithRoleBatch(stub), "u-target", label)

	require.NotNil(t, got)
	assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeInternal),
		"want INTERNAL wire code, got %v", got)
	assert.Equal(t, "internal server error", got.Message)
	assert.Contains(t, buf.String(), label,
		"expected the caller label in the logged error_chain, got %q", buf.String())
}

func TestClassifyLoaderErr_CancelledContexts(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
	}{
		{"context.Canceled", context.Canceled},
		{"context.DeadlineExceeded", context.DeadlineExceeded},
		{"wrapped context.Canceled", eris.Wrap(context.Canceled, "loader: batch")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := classifyLoaderErr(context.Background(), tc.err, "resolver: test")
			require.NotNil(t, got)
			assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeCancelled),
				"want CANCELLED wire code for %s, got %v", tc.name, got)
		})
	}
}

func TestClassifyLoaderErr_GenericErrorIsInternalWithLabel(t *testing.T) {
	// Keep this test serial because it changes the global slog default.
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	const label = "resolver: owner"
	got := classifyLoaderErr(context.Background(), errors.New("db down"), label)

	require.NotNil(t, got)
	assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeInternal),
		"want INTERNAL wire code for a generic loader error, got %v", got)
	assert.Contains(t, buf.String(), label,
		"expected the wrap label to appear in the logged error_chain, got %q", buf.String())
}

func TestNewNoVariantSetError_MessageAndCode(t *testing.T) {
	// Keep this test serial because it changes the global slog default.
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := newNoVariantSetError(context.Background(), "CreateCardOutcome")

	require.NotNil(t, got)
	assert.True(t, gqlerrtest.IsCode(got, gqlerr.CodeInternal),
		"want INTERNAL wire code, got %v", got)
	assert.Contains(t, buf.String(), "resolver: CreateCardOutcome has no variant set",
		"expected the exact no-variant message in the logged error_chain, got %q", buf.String())
}
