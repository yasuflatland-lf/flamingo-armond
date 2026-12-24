package resolver

import (
	"context"
	"errors"
	"log/slog"

	"backend/graph/model"
	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/gqlerr"
	"backend/internal/usecase"
)

func decodePageCursor(raw *string) *usecase.PageCursor {
	if raw == nil {
		return nil
	}
	if *raw == "" {
		return &usecase.PageCursor{}
	}
	p, err := cursor.Decode(*raw)
	if err != nil || p.ID == "" {
		return &usecase.PageCursor{Malformed: true}
	}
	return &usecase.PageCursor{
		ID:          p.ID,
		HasOrdering: p.HasOrdering,
		Ordering:    usecase.PageOrdering{OrderBy: p.OrderBy, Direction: p.Direction},
		OrderKey:    p.OrderKey,
	}
}

func cursorEncoderFor[T any](conn *usecase.Connection[T]) func(string) string {
	if conn.Ordering == (usecase.PageOrdering{}) {
		return cursor.Encode
	}
	return orderedCursorEncoder(conn.Ordering, conn.OrderKeys)
}

// Boundary cursors must match the corresponding edge cursors byte for byte.
func encodeBoundaryCursor(enc func(string) string, id string) *string {
	if id == "" {
		return nil
	}
	s := enc(id)
	return &s
}

// A client may edit the ordering key between page requests, so the cursor needs its original value.
func orderedCursorEncoder(ord usecase.PageOrdering, keys map[string]string) func(string) string {
	return func(id string) string {
		return cursor.EncodeV2(cursor.Payload{
			ID:        id,
			OrderBy:   ord.OrderBy,
			Direction: ord.Direction,
			OrderKey:  keys[id],
		})
	}
}

func buildPageInfo(hasNext, hasPrev bool, start, end *string) *model.PageInfo {
	return &model.PageInfo{
		HasNextPage:     hasNext,
		HasPreviousPage: hasPrev,
		StartCursor:     start,
		EndCursor:       end,
	}
}

func buildEdges[Item any, Node any, Edge any](
	ctx context.Context,
	items []Item,
	label string,
	enc func(string) string,
	toNode func(Item) *Node,
	getID func(Item) string,
	mkEdge func(cur string, n *Node) *Edge,
) []*Edge {
	edges := make([]*Edge, 0, len(items))
	for _, item := range items {
		n := toNode(item)
		if n == nil {
			slog.WarnContext(ctx, label+": skipping nil entry")
			continue
		}
		edges = append(edges, mkEdge(enc(getID(item)), n))
	}
	return edges
}

type connectionParts[E any] struct {
	Edges      []*E
	PageInfo   *model.PageInfo
	CountTotal model.TotalCountFunc
}

func toConnectionParts[T, N, E any](
	ctx context.Context, label string, conn *usecase.Connection[T],
	toNode func(T) *N, getID func(T) string, mkEdge func(cur string, n *N) *E,
) connectionParts[E] {
	if conn == nil {
		return connectionParts[E]{
			Edges:      []*E{},
			PageInfo:   &model.PageInfo{},
			CountTotal: func(context.Context) (int64, error) { return 0, nil },
		}
	}
	enc := cursorEncoderFor(conn)
	return connectionParts[E]{
		Edges: buildEdges(ctx, conn.Items, label, enc, toNode, getID, mkEdge),
		PageInfo: buildPageInfo(conn.HasNext, conn.HasPrev,
			encodeBoundaryCursor(enc, conn.StartCur), encodeBoundaryCursor(enc, conn.EndCur)),
		CountTotal: conn.CountTotal,
	}
}

func toCardConnectionModel(ctx context.Context, out *usecase.Connection[*domain.Card]) *model.CardConnection {
	parts := toConnectionParts(ctx, "toCardConnectionModel", out,
		toCardModel,
		func(c *domain.Card) string { return string(c.ID) },
		func(cur string, n *model.Card) *model.CardEdge { return &model.CardEdge{Cursor: cur, Node: n} },
	)
	return &model.CardConnection{Edges: parts.Edges, PageInfo: parts.PageInfo, CountTotal: parts.CountTotal}
}

func toCardgroupConnectionModel(ctx context.Context, out *usecase.Connection[*domain.Cardgroup]) *model.CardgroupConnection {
	parts := toConnectionParts(ctx, "toCardgroupConnectionModel", out,
		toCardgroupModel,
		func(cg *domain.Cardgroup) string { return string(cg.ID) },
		func(cur string, n *model.Cardgroup) *model.CardgroupEdge {
			return &model.CardgroupEdge{Cursor: cur, Node: n}
		},
	)
	return &model.CardgroupConnection{Edges: parts.Edges, PageInfo: parts.PageInfo, CountTotal: parts.CountTotal}
}

func toMasterCatalogConnectionModel(ctx context.Context, out *usecase.Connection[*usecase.MasterCatalogItem]) *model.MasterCatalogConnection {
	parts := toConnectionParts(ctx, "toMasterCatalogConnectionModel", out,
		toMasterCardgroupModel,
		func(item *usecase.MasterCatalogItem) string { return string(item.Cardgroup.ID) },
		func(cur string, n *model.MasterCardgroup) *model.MasterCatalogEdge {
			return &model.MasterCatalogEdge{Cursor: cur, Node: n}
		},
	)
	return &model.MasterCatalogConnection{Edges: parts.Edges, PageInfo: parts.PageInfo, CountTotal: parts.CountTotal}
}

func toMasterCardConnectionModel(ctx context.Context, out *usecase.Connection[*domain.MasterCard]) *model.MasterCardConnection {
	parts := toConnectionParts(ctx, "toMasterCardConnectionModel", out,
		toMasterCardModel,
		func(c *domain.MasterCard) string { return string(c.ID) },
		func(cur string, n *model.MasterCard) *model.MasterCardEdge {
			return &model.MasterCardEdge{Cursor: cur, Node: n}
		},
	)
	return &model.MasterCardConnection{Edges: parts.Edges, PageInfo: parts.PageInfo, CountTotal: parts.CountTotal}
}

func toUserConnectionModel(ctx context.Context, out *usecase.Connection[*domain.User]) *model.UserConnection {
	parts := toConnectionParts(ctx, "toUserConnectionModel", out,
		toUserModel,
		func(u *domain.User) string { return string(u.ID) },
		func(cur string, n *model.User) *model.UserEdge { return &model.UserEdge{Cursor: cur, Node: n} },
	)
	return &model.UserConnection{Edges: parts.Edges, PageInfo: parts.PageInfo, CountTotal: parts.CountTotal}
}

func resolveTotalCount(ctx context.Context, count model.TotalCountFunc) (int, error) {
	if count == nil {
		return 0, gqlerr.Internal(ctx, errors.New("connection: missing total count function"))
	}
	total, err := count(ctx)
	if err != nil {
		return 0, gqlerr.FromUsecaseError(ctx, err)
	}
	return int(total), nil
}
