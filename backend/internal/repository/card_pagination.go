package repository

import (
	"context"
	"strings"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"

	"backend/internal/domain"
)

type SortOrder string

const (
	SortAsc  SortOrder = "ASC"
	SortDesc SortOrder = "DESC"
)

type CardCursor struct {
	ID        string
	CreatedAt time.Time
	Position  int
}

func cardsInGroup(db *gorm.DB, cardgroupID domain.CardgroupID, search *string) *gorm.DB {
	base := db.Model(&gormCard{}).Where("cards.cardgroup_id = ?", cardgroupID)

	if pattern, ok := searchLikePattern(search); ok {
		base = base.Where("(cards.front ILIKE ? OR cards.back ILIKE ?)", pattern, pattern)
	}
	return base
}

func (r *cardRepo) CountByCardgroup(ctx context.Context, cardgroupID domain.CardgroupID, search *string) (int64, error) {
	page := pageQuery[gormCard, *domain.Card]{
		count: cardsInGroup(r.db.WithContext(ctx), cardgroupID, search),
		wrap:  pageQueryWrap{count: "repository: count cards by cardgroup"},
	}
	return page.total()
}

func (r *cardRepo) FindPageByCardgroup(
	ctx context.Context,
	cardgroupID domain.CardgroupID,
	after *CardCursor,
	first int,
	search *string,
) ([]*domain.Card, error) {
	var afterID *string
	if after != nil {
		afterID = &after.ID
	}
	page := pageQuery[gormCard, *domain.Card]{
		rows:    cardsInGroup(r.db.WithContext(ctx), cardgroupID, search),
		order:   CardBatchOrder,
		spec:    cardCursorSpec("cards", after),
		afterID: afterID,
		toDomain: func(row gormCard) (*domain.Card, error) {
			return cardToDomain(row), nil
		},
		wrap: pageQueryWrap{
			cursor: "repository: build cursor where",
			find:   "repository: find page by cardgroup",
		},
	}
	return page.window(first)
}

func cardBatchOrderBy(alias string) string {
	return buildOrderClause(cardCursorSpec(alias, nil), CardBatchOrder.Direction)
}

func cardCursorSpec(alias string, after *CardCursor) cursorSpec {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return cursorSpec{
		alias:    alias,
		orderCol: prefix + CardBatchOrder.Key.column(),
		tieCol:   prefix + CardBatchOrder.TieKey.column(),
		tieDir:   CardBatchOrder.TieDirection,
		idDir:    CardBatchOrder.IDDirection,
		fieldValue: func() (any, error) {
			if after == nil {
				return nil, eris.New("repository: card: cursor missing created_at")
			}
			return after.CreatedAt, nil
		},
		tieValue: func() (any, error) {
			if after == nil {
				return nil, eris.New("repository: card: cursor missing position")
			}
			return after.Position, nil
		},
	}
}

func coalesceUserIDForJoin(userID string) string {
	if strings.TrimSpace(userID) == "" {
		return "00000000-0000-0000-0000-000000000000"
	}
	return userID
}
