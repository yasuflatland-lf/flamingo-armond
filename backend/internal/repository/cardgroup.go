package repository

import (
	"context"
	"errors"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"backend/internal/domain"
)

type CardgroupCursor struct {
	ID        string
	UpdatedAt *time.Time
}

type gormCardgroup struct {
	ID        string    `gorm:"column:id;primaryKey;type:uuid"`
	OwnerID   string    `gorm:"column:owner_id"`
	Name      string    `gorm:"column:name"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;->"`
}

func (gormCardgroup) TableName() string { return "cardgroups" }

type CardgroupUpdate struct {
	Name *domain.CardgroupName
}

// A JWT can outlive its owner. ErrNotFound would suggest the cardgroup itself is missing.
var ErrCardgroupOwnerNotFound = errors.New("repository: cardgroup: owner not found")

// Isolating the classifier lets tests simulate the foreign key race without a live database.
func classifyCardgroupOwnerFKError(err error) error {
	if pgConstraintViolation(err, "23503", "owner_id") {
		return ErrCardgroupOwnerNotFound
	}
	return nil
}

type CardgroupRepository interface {
	FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error)
	FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Cardgroup, error)
	FindPageByOwner(
		ctx context.Context,
		ownerID domain.UserID,
		after *CardgroupCursor,
		first int,
		search *string,
	) ([]*domain.Cardgroup, error)
	CountByOwnerMatching(ctx context.Context, ownerID domain.UserID, search *string) (int64, error)
	CountByOwnerTx(ctx context.Context, tx Tx, ownerID domain.UserID) (int64, error)
	CreateTx(ctx context.Context, tx Tx, cg *domain.Cardgroup) error
	AcquireUserCardgroupLockTx(ctx context.Context, tx Tx, userID domain.UserID) error
	Update(ctx context.Context, id domain.CardgroupID, patch CardgroupUpdate) (*domain.Cardgroup, error)
	Delete(ctx context.Context, id domain.CardgroupID) error
}

type cardgroupRepo struct{ db *gorm.DB }

func NewCardgroupRepository(db *gorm.DB) CardgroupRepository { return &cardgroupRepo{db: db} }

func (r *cardgroupRepo) FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error) {
	var row gormCardgroup
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if err != nil {
		// SQLSTATE 22P02 identifies an invalid ID only if no other client-controlled parameter can cause it.
		if errors.Is(err, gorm.ErrRecordNotFound) || pgInvalidTextRepresentation(err) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, "repository: cardgroup: find by id")
	}
	return cardgroupToDomain(row), nil
}

func cardgroupsByOwner(db *gorm.DB, ownerID domain.UserID, search *string) *gorm.DB {
	base := db.Model(&gormCardgroup{}).Where("owner_id = ?", ownerID)
	if pattern, ok := searchLikePattern(search); ok {
		base = base.Where("name ILIKE ?", pattern)
	}
	return base
}

func (r *cardgroupRepo) CountByOwnerMatching(ctx context.Context, ownerID domain.UserID, search *string) (int64, error) {
	page := pageQuery[gormCardgroup, *domain.Cardgroup]{
		count: cardgroupsByOwner(r.db.WithContext(ctx), ownerID, search),
		wrap:  pageQueryWrap{count: "repository: cardgroup: count by owner"},
	}
	return page.total()
}

func (r *cardgroupRepo) FindPageByOwner(
	ctx context.Context,
	ownerID domain.UserID,
	after *CardgroupCursor,
	first int,
	search *string,
) ([]*domain.Cardgroup, error) {
	var afterID *string
	if after != nil {
		afterID = &after.ID
	}
	page := pageQuery[gormCardgroup, *domain.Cardgroup]{
		rows:    cardgroupsByOwner(r.db.WithContext(ctx), ownerID, search),
		order:   CardgroupPageOrder,
		spec:    cardgroupCursorSpec(after),
		afterID: afterID,
		toDomain: func(row gormCardgroup) (*domain.Cardgroup, error) {
			return cardgroupToDomain(row), nil
		},
		wrap: pageQueryWrap{
			cursor: "repository: cardgroup: build cursor where",
			find:   "repository: cardgroup: find page by owner",
		},
	}
	return page.window(first)
}

func (r *cardgroupRepo) CountByOwnerTx(ctx context.Context, tx Tx, ownerID domain.UserID) (int64, error) {
	var total int64
	if err := tx.conn().WithContext(ctx).Model(&gormCardgroup{}).Where("owner_id = ?", ownerID).Count(&total).Error; err != nil {
		return 0, eris.Wrap(err, "repository: cardgroup: count by owner tx")
	}
	return total, nil
}

func cardgroupCursorSpec(c *CardgroupCursor) cursorSpec {
	return cursorSpec{
		alias:      "",
		orderCol:   CardgroupPageOrder.Key.column(),
		isIDOrder:  CardgroupPageOrder.Key == SortByID,
		fieldValue: func() (any, error) { return cardgroupCursorFieldValue(c) },
	}
}

func cardgroupCursorFieldValue(c *CardgroupCursor) (any, error) {
	if c.UpdatedAt != nil {
		return *c.UpdatedAt, nil
	}
	return nil, eris.New("repository: cardgroup: cursor missing updated_at column")
}

// An empty ID list could cause an unfiltered table scan.
func (r *cardgroupRepo) FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Cardgroup, error) {
	if len(ids) == 0 {
		return map[string]*domain.Cardgroup{}, nil
	}
	var rows []gormCardgroup
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: cardgroup: find by ids")
	}
	out := make(map[string]*domain.Cardgroup, len(rows))
	for i := range rows {
		cg := cardgroupToDomain(rows[i])
		out[string(cg.ID)] = cg
	}
	return out, nil
}

func (r *cardgroupRepo) CreateTx(ctx context.Context, tx Tx, cg *domain.Cardgroup) error {
	row := cardgroupToRow(cg)
	if err := tx.conn().WithContext(ctx).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "updated_at"}}}).
		Create(row).Error; err != nil {
		if fkErr := classifyCardgroupOwnerFKError(err); fkErr != nil {
			return fkErr
		}
		if classified := classifyTextLengthViolation(err); classified != nil {
			return classified
		}
		return eris.Wrap(err, "repository: cardgroup: create tx")
	}
	cg.UpdatedAt = row.UpdatedAt
	return nil
}

// Quota checks and inserts must serialize per owner to prevent concurrent writes from exceeding the quota.
// The fixed namespace avoids contention with unrelated advisory locks.
func (r *cardgroupRepo) AcquireUserCardgroupLockTx(ctx context.Context, tx Tx, userID domain.UserID) error {
	if err := tx.conn().WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(0, hashtext(?))", userID).Error; err != nil {
		return eris.Wrap(err, "repository: cardgroup: acquire user cardgroup lock")
	}
	return nil
}

func (r *cardgroupRepo) Update(ctx context.Context, id domain.CardgroupID, patch CardgroupUpdate) (*domain.Cardgroup, error) {
	updates := map[string]any{}
	if patch.Name != nil {
		updates["name"] = string(*patch.Name)
	}
	if len(updates) == 0 {
		return r.FindByID(ctx, id)
	}

	res := r.db.WithContext(ctx).Model(&gormCardgroup{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		if classified := classifyTextLengthViolation(res.Error); classified != nil {
			return nil, classified
		}
		return nil, eris.Wrap(res.Error, "repository: cardgroup: update")
	}
	// The database trigger refreshes updated_at.
	return refetchAfterUpdate(res.RowsAffected, ErrNotFound,
		func() (*domain.Cardgroup, error) { return r.FindByID(ctx, id) }, "")
}

func (r *cardgroupRepo) Delete(ctx context.Context, id domain.CardgroupID) error {
	res := r.db.WithContext(ctx).Where("id = ?", id).Delete(&gormCardgroup{})
	if res.Error != nil {
		return eris.Wrap(res.Error, "repository: cardgroup: delete")
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func cardgroupToRow(cg *domain.Cardgroup) *gormCardgroup {
	return &gormCardgroup{
		ID:        string(cg.ID),
		OwnerID:   string(cg.OwnerID),
		Name:      string(cg.Name),
		CreatedAt: cg.CreatedAt,
		UpdatedAt: cg.UpdatedAt,
	}
}

func cardgroupToDomain(g gormCardgroup) *domain.Cardgroup {
	return &domain.Cardgroup{
		ID:        domain.CardgroupID(g.ID),
		OwnerID:   domain.UserID(g.OwnerID),
		Name:      domain.CardgroupName(g.Name),
		CreatedAt: g.CreatedAt,
		UpdatedAt: g.UpdatedAt,
	}
}
