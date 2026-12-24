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

type MasterCatalogCursor struct {
	ID        string
	SortOrder *int
}

type MasterCatalogItem struct {
	Cardgroup *domain.MasterCardgroup
	CardCount int64
}

// Embedding gormMasterCardgroup would let TableName() override the outer scan target.
type gormMasterCardgroup struct {
	ID               string    `gorm:"column:id;primaryKey;type:uuid"`
	Name             string    `gorm:"column:name"`
	Description      *string   `gorm:"column:description"`
	Version          int       `gorm:"column:version"`
	Status           string    `gorm:"column:status"`
	IsDefaultStarter bool      `gorm:"column:is_default_starter"`
	SortOrder        int       `gorm:"column:sort_order"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at;->"`
}

func (gormMasterCardgroup) TableName() string { return "master_cardgroups" }

const findMasterCardgroupPrefix = "repository: master cardgroup: find by id"

// Only package-defined literals are safe to interpolate as SQL aliases.
func whereCatalogVisible(db *gorm.DB, alias string) *gorm.DB {
	return db.Where(alias+".status = ?", string(domain.MasterStatusPublished)).
		Where("EXISTS (SELECT 1 FROM master_cards mc WHERE mc.master_cardgroup_id = " + alias + ".id)")
}

type MasterCardgroupUpdate struct {
	Name             *string
	Description      *string
	SortOrder        *int
	IsDefaultStarter *bool
}

type MasterCardgroupRepository interface {
	FindByID(ctx context.Context, id string) (*domain.MasterCardgroup, error)
	EnsureByName(ctx context.Context, name string, now time.Time) (*domain.MasterCardgroup, error)
	CreateTx(ctx context.Context, tx Tx, m *domain.MasterCardgroup) error
	UpdateTx(ctx context.Context, tx Tx, id string, patch MasterCardgroupUpdate) (*domain.MasterCardgroup, error)
	DeleteTx(ctx context.Context, tx Tx, id string) error
	ListPublishedDefaultStartersTx(ctx context.Context, tx Tx) ([]*domain.MasterCardgroup, error)
	FindPublishedPage(
		ctx context.Context,
		after *MasterCatalogCursor,
		first int,
		search *string,
	) ([]*MasterCatalogItem, error)
	CountPublished(ctx context.Context, search *string) (int64, error)
	CountCards(ctx context.Context, masterCardgroupID string) (int64, error)
	CountCardsTx(ctx context.Context, tx Tx, masterCardgroupID string) (int64, error)
	FindPublishedByID(ctx context.Context, id string) (*domain.MasterCardgroup, error)
	FindPublishedByIDTx(ctx context.Context, tx Tx, id string) (*domain.MasterCardgroup, error)
	FindPageAnyStatus(
		ctx context.Context,
		after *MasterCatalogCursor,
		first int,
		search *string,
	) ([]*MasterCatalogItem, error)
	CountAnyStatus(ctx context.Context, search *string) (int64, error)
	FindByIDForUpdateTx(ctx context.Context, tx Tx, id string) (*domain.MasterCardgroup, error)
	SaveLifecycleTx(ctx context.Context, tx Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error)
}

type masterCardgroupRepo struct{ db *gorm.DB }

func NewMasterCardgroupRepository(db *gorm.DB) MasterCardgroupRepository {
	return &masterCardgroupRepo{db: db}
}

func (r *masterCardgroupRepo) FindByID(ctx context.Context, id string) (*domain.MasterCardgroup, error) {
	return findMasterCardgroupByID(r.db.WithContext(ctx), id, findMasterCardgroupPrefix)
}

// A separate connection cannot see the transaction's uncommitted writes.
func findMasterCardgroupByID(db *gorm.DB, id, prefix string) (*domain.MasterCardgroup, error) {
	var row gormMasterCardgroup
	if err := db.Where("id = ?", id).Take(&row).Error; err != nil {
		// SQLSTATE 22P02 identifies an invalid ID only if no other client-controlled parameter can cause it.
		if errors.Is(err, gorm.ErrRecordNotFound) || pgInvalidTextRepresentation(err) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, prefix)
	}
	return masterCardgroupToDomain(row)
}

const masterCardgroupsNameIndex = "uq_master_cardgroups_name_lower"

var ErrMasterCardgroupDuplicateName = errors.New("repository: master cardgroup: duplicate name")

func classifyMasterCardgroupDuplicateName(err error) error {
	if pgConstraintViolation(err, "23505", masterCardgroupsNameIndex) {
		return ErrMasterCardgroupDuplicateName
	}
	return nil
}

func masterCardgroupWriteError(err error, prefix string) error {
	if classified := classifyMasterCardgroupDuplicateName(err); classified != nil {
		return classified
	}
	if classified := classifyTextLengthViolation(err); classified != nil {
		return classified
	}
	return eris.Wrap(err, prefix)
}

// The lock coordinates concurrent syncs. The unique index also protects against admin writes.
// The database length check is looser than the domain's grapheme limit.
func (r *masterCardgroupRepo) EnsureByName(ctx context.Context, name string, now time.Time) (*domain.MasterCardgroup, error) {
	cgName, err := domain.ParseCardgroupName(name)
	if err != nil {
		return nil, eris.Wrap(err, "repository: master cardgroup: ensure by name: parse name")
	}
	canonical := cgName.String()

	var out *domain.MasterCardgroup
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?), hashtext(lower(?)))", "master", canonical).Error; err != nil {
			return eris.Wrap(err, "repository: master cardgroup: ensure by name: advisory lock")
		}

		var row gormMasterCardgroup
		err := tx.Where("lower(name) = lower(?)", canonical).Take(&row).Error
		if err == nil {
			out, err = masterCardgroupToDomain(row)
			return err
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return eris.Wrap(err, "repository: master cardgroup: ensure by name: lookup")
		}

		m, err := domain.NewMasterCardgroup(cgName, domain.Description{}, false, 0, now)
		if err != nil {
			return eris.Wrap(err, "repository: master cardgroup: ensure by name: construct")
		}
		row = masterCardgroupFromDomain(m)
		if err := tx.
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "updated_at"}}}).
			Create(&row).Error; err != nil {
			return masterCardgroupWriteError(err, "repository: master cardgroup: ensure by name: create")
		}
		out, err = masterCardgroupToDomain(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *masterCardgroupRepo) CreateTx(ctx context.Context, tx Tx, m *domain.MasterCardgroup) error {
	row := masterCardgroupFromDomain(m)
	if err := tx.conn().WithContext(ctx).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "updated_at"}}}).
		Create(&row).Error; err != nil {
		return masterCardgroupWriteError(err, "repository: master cardgroup: create")
	}
	m.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *masterCardgroupRepo) UpdateTx(ctx context.Context, tx Tx, id string, patch MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
	updates := map[string]any{}
	if patch.Name != nil {
		updates["name"] = *patch.Name
	}
	if patch.Description != nil {
		updates["description"] = *patch.Description
	}
	if patch.SortOrder != nil {
		updates["sort_order"] = *patch.SortOrder
	}
	if patch.IsDefaultStarter != nil {
		updates["is_default_starter"] = *patch.IsDefaultStarter
	}
	if len(updates) == 0 {
		return findMasterCardgroupByID(tx.conn().WithContext(ctx), id, findMasterCardgroupPrefix)
	}

	res := tx.conn().WithContext(ctx).Model(&gormMasterCardgroup{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return nil, masterCardgroupWriteError(res.Error, "repository: master cardgroup: update")
	}
	// The database trigger refreshes updated_at.
	return refetchAfterUpdate(res.RowsAffected, ErrNotFound,
		func() (*domain.MasterCardgroup, error) {
			return findMasterCardgroupByID(tx.conn().WithContext(ctx), id, findMasterCardgroupPrefix)
		}, "")
}

func (r *masterCardgroupRepo) DeleteTx(ctx context.Context, tx Tx, id string) error {
	res := tx.conn().WithContext(ctx).Where("id = ?", id).Delete(&gormMasterCardgroup{})
	if res.Error != nil {
		return eris.Wrap(res.Error, "repository: master cardgroup: delete")
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// The seed holds the per-owner lock and should not need a second pooled connection.
func (r *masterCardgroupRepo) ListPublishedDefaultStartersTx(ctx context.Context, tx Tx) ([]*domain.MasterCardgroup, error) {
	var rows []gormMasterCardgroup
	if err := whereCatalogVisible(tx.conn().WithContext(ctx), "master_cardgroups").
		Where("is_default_starter").
		Order("sort_order, id").
		Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: master cardgroup: list default starters")
	}
	out := make([]*domain.MasterCardgroup, len(rows))
	for i := range rows {
		m, err := masterCardgroupToDomain(rows[i])
		if err != nil {
			return nil, err
		}
		out[i] = m
	}
	return out, nil
}

func (r *masterCardgroupRepo) FindPublishedByID(ctx context.Context, id string) (*domain.MasterCardgroup, error) {
	return findPublishedMasterCardgroupByID(r.db.WithContext(ctx), id)
}

// FOR SHARE prevents an unpublish between the visibility check and the copy.
// The cards need no lock because writers check for emptiness using the cards they consume.
func (r *masterCardgroupRepo) FindPublishedByIDTx(ctx context.Context, tx Tx, id string) (*domain.MasterCardgroup, error) {
	return findPublishedMasterCardgroupByID(
		tx.conn().WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}), id)
}

func findPublishedMasterCardgroupByID(db *gorm.DB, id string) (*domain.MasterCardgroup, error) {
	var row gormMasterCardgroup
	err := whereCatalogVisible(db, "master_cardgroups").
		Where("id = ?", id).
		Take(&row).Error
	if err != nil {
		// SQLSTATE 22P02 identifies an invalid ID only if no other client-controlled parameter can cause it.
		if errors.Is(err, gorm.ErrRecordNotFound) || pgInvalidTextRepresentation(err) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, "repository: master cardgroup: find published by id")
	}
	return masterCardgroupToDomain(row)
}

func (r *masterCardgroupRepo) FindByIDForUpdateTx(ctx context.Context, tx Tx, id string) (*domain.MasterCardgroup, error) {
	return findMasterCardgroupByID(
		tx.conn().WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}), id,
		"repository: master cardgroup: find by id for update")
}

// The database trigger refreshes updated_at.
func (r *masterCardgroupRepo) SaveLifecycleTx(ctx context.Context, tx Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
	const prefix = "repository: master cardgroup: save lifecycle"
	db := tx.conn().WithContext(ctx)
	res := db.Model(&gormMasterCardgroup{}).Where("id = ?", m.ID).
		Updates(map[string]any{"status": string(m.Status), "version": m.Version})
	if res.Error != nil {
		return nil, eris.Wrap(res.Error, prefix)
	}
	return refetchAfterUpdate(res.RowsAffected, ErrNotFound,
		func() (*domain.MasterCardgroup, error) {
			return findMasterCardgroupByID(db, m.ID, findMasterCardgroupPrefix)
		}, prefix)
}

func masterCardgroupToDomain(g gormMasterCardgroup) (*domain.MasterCardgroup, error) {
	status := domain.MasterCardgroupStatus(g.Status)
	if !status.IsValid() {
		return nil, eris.Errorf("repository: master cardgroup: invalid status %q", g.Status)
	}
	return &domain.MasterCardgroup{
		ID:               g.ID,
		Name:             domain.CardgroupName(g.Name),
		Description:      domain.DescriptionFromPtr(g.Description),
		Version:          g.Version,
		Status:           status,
		IsDefaultStarter: g.IsDefaultStarter,
		SortOrder:        g.SortOrder,
		CreatedAt:        g.CreatedAt,
		UpdatedAt:        g.UpdatedAt,
	}, nil
}

func masterCardgroupFromDomain(m *domain.MasterCardgroup) gormMasterCardgroup {
	return gormMasterCardgroup{
		ID:               m.ID,
		Name:             string(m.Name),
		Description:      m.Description.Ptr(),
		Version:          m.Version,
		Status:           string(m.Status),
		IsDefaultStarter: m.IsDefaultStarter,
		SortOrder:        m.SortOrder,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}
