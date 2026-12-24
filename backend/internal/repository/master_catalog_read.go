package repository

import (
	"context"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"

	"backend/internal/domain"
)

// Embedding gormMasterCardgroup exposes TableName(), causing GORM to leave embedded fields at zero values.
type gormMasterCatalogRow struct {
	ID               string    `gorm:"column:id"`
	Name             string    `gorm:"column:name"`
	Description      *string   `gorm:"column:description"`
	Version          int       `gorm:"column:version"`
	Status           string    `gorm:"column:status"`
	IsDefaultStarter bool      `gorm:"column:is_default_starter"`
	SortOrder        int       `gorm:"column:sort_order"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
	CardCount        int64     `gorm:"column:card_count"`
}

func (r gormMasterCatalogRow) toGorm() gormMasterCardgroup {
	return gormMasterCardgroup{
		ID:               r.ID,
		Name:             r.Name,
		Description:      r.Description,
		Version:          r.Version,
		Status:           r.Status,
		IsDefaultStarter: r.IsDefaultStarter,
		SortOrder:        r.SortOrder,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

func (r *masterCardgroupRepo) CountCards(ctx context.Context, masterCardgroupID domain.MasterCardgroupID) (int64, error) {
	return countMasterCards(r.db.WithContext(ctx), masterCardgroupID)
}

func (r *masterCardgroupRepo) CountCardsTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID) (int64, error) {
	return countMasterCards(tx.conn().WithContext(ctx), masterCardgroupID)
}

func countMasterCards(db *gorm.DB, masterCardgroupID domain.MasterCardgroupID) (int64, error) {
	var total int64
	if err := db.Table("master_cards").
		Where("master_cardgroup_id = ?", masterCardgroupID).
		Count(&total).Error; err != nil {
		return 0, eris.Wrap(err, "repository: master cardgroup: count cards")
	}
	return total, nil
}

func masterCatalogCursorSpec(c *MasterCatalogCursor) cursorSpec {
	return cursorSpec{
		alias:      "mcg",
		orderCol:   "mcg." + MasterCatalogPageOrder.Key.column(),
		isIDOrder:  MasterCatalogPageOrder.Key == SortByID,
		fieldValue: func() (any, error) { return masterCatalogCursorFieldValue(c) },
	}
}

func masterCatalogCursorFieldValue(c *MasterCatalogCursor) (any, error) {
	if c.SortOrder != nil {
		return *c.SortOrder, nil
	}
	return nil, eris.New("repository: master cardgroup: cursor missing sort_order column")
}

func catalogMatching(db *gorm.DB, alias string, publishedOnly bool, search *string) *gorm.DB {
	if publishedOnly {
		db = whereCatalogVisible(db, alias)
	}
	if pattern, ok := searchLikePattern(search); ok {
		db = db.Where(alias+".name ILIKE ?", pattern)
	}
	return db
}

func (r *masterCardgroupRepo) CountPublished(ctx context.Context, search *string) (int64, error) {
	return r.countCatalog(ctx, true, search)
}

func (r *masterCardgroupRepo) CountAnyStatus(ctx context.Context, search *string) (int64, error) {
	return r.countCatalog(ctx, false, search)
}

func (r *masterCardgroupRepo) countCatalog(ctx context.Context, publishedOnly bool, search *string) (int64, error) {
	db := r.db.WithContext(ctx).Model(&gormMasterCardgroup{})
	page := pageQuery[gormMasterCatalogRow, *MasterCatalogItem]{
		count: catalogMatching(db, "master_cardgroups", publishedOnly, search),
		wrap:  pageQueryWrap{count: "repository: master cardgroup: count catalog page"},
	}
	return page.total()
}

func (r *masterCardgroupRepo) findCatalogPage(
	ctx context.Context,
	after *MasterCatalogCursor,
	first int,
	search *string,
	publishedOnly bool,
) ([]*MasterCatalogItem, error) {
	q := r.db.WithContext(ctx).
		Table("master_cardgroups AS mcg").
		Select("mcg.*, (SELECT COUNT(*) FROM master_cards mc WHERE mc.master_cardgroup_id = mcg.id) AS card_count")
	q = catalogMatching(q, "mcg", publishedOnly, search)

	var afterID *string
	if after != nil {
		afterID = &after.ID
	}
	page := pageQuery[gormMasterCatalogRow, *MasterCatalogItem]{
		rows:    q,
		order:   MasterCatalogPageOrder,
		spec:    masterCatalogCursorSpec(after),
		afterID: afterID,
		toDomain: func(row gormMasterCatalogRow) (*MasterCatalogItem, error) {
			cg, err := masterCardgroupToDomain(row.toGorm())
			if err != nil {
				return nil, err
			}
			return &MasterCatalogItem{Cardgroup: cg, CardCount: row.CardCount}, nil
		},
		wrap: pageQueryWrap{
			cursor: "repository: master cardgroup: build catalog cursor where",
			find:   "repository: master cardgroup: find catalog page",
		},
	}
	return page.window(first)
}

func (r *masterCardgroupRepo) FindPublishedPage(
	ctx context.Context,
	after *MasterCatalogCursor,
	first int,
	search *string,
) ([]*MasterCatalogItem, error) {
	return r.findCatalogPage(ctx, after, first, search, true)
}

// Admins need to find and fix published decks that have lost all their cards.
func (r *masterCardgroupRepo) FindPageAnyStatus(
	ctx context.Context,
	after *MasterCatalogCursor,
	first int,
	search *string,
) ([]*MasterCatalogItem, error) {
	return r.findCatalogPage(ctx, after, first, search, false)
}
