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

var ErrMasterCardgroupNotFound = errors.Join(
	errors.New("repository: master card: master cardgroup not found"),
	ErrNotFound,
)

// Isolating the classifier lets tests simulate the foreign key race without a live database.
func classifyMasterCardFKError(err error) error {
	if pgConstraintViolation(err, "23503", "master_cardgroup_id") {
		return ErrMasterCardgroupNotFound
	}
	return nil
}

const masterCardsFrontIndex = "uq_master_cards_cg_front"

func classifyMasterCardDuplicateFront(err error) error {
	if pgConstraintViolation(err, "23505", masterCardsFrontIndex) {
		return ErrCardDuplicateFront
	}
	return nil
}

// Embedding gormMasterCard in another scan target confuses GORM's schema parser because of TableName().
type gormMasterCard struct {
	ID                string    `gorm:"column:id;primaryKey;type:uuid"`
	MasterCardgroupID string    `gorm:"column:master_cardgroup_id"`
	Front             string    `gorm:"column:front"`
	Back              string    `gorm:"column:back"`
	CreatedAt         time.Time `gorm:"column:created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at;->"`
	Position          int       `gorm:"column:position"`
}

func (gormMasterCard) TableName() string { return "master_cards" }

type MasterCardCursor struct {
	ID       string
	Position *int
}

type MasterCardUpdate struct {
	Front *domain.CardText
	Back  *domain.CardText
}

type MasterCardRepository interface {
	ListByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error)
	ListByMasterCardgroupTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error)
	FindByID(ctx context.Context, id domain.MasterCardID) (*domain.MasterCard, error)
	FindByMasterCardgroupAndFront(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, front string) (*domain.MasterCard, error)
	UpdateTx(ctx context.Context, tx Tx, id domain.MasterCardID, patch MasterCardUpdate) (*domain.MasterCard, error)
	DeleteManyTx(ctx context.Context, tx Tx, ids []domain.MasterCardID) (int64, error)
	FindPageByMasterCardgroup(
		ctx context.Context,
		masterCardgroupID domain.MasterCardgroupID,
		after *MasterCardCursor,
		first int,
		search *string,
	) ([]*domain.MasterCard, error)
	CountByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, search *string) (int64, error)
	CreateTx(ctx context.Context, tx Tx, c *domain.MasterCard) error
	UpsertManyTx(ctx context.Context, tx Tx, cards []*domain.MasterCard) (UpsertManyTxResult, error)
	UpsertManyKeepPositionTx(ctx context.Context, tx Tx, cards []*domain.MasterCard) (UpsertManyTxResult, error)
	ListFrontsByMasterCardgroupTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID) ([]string, error)
	DeleteByMasterCardgroupAndFrontsTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID, fronts []string) (int64, error)
	DeleteTx(ctx context.Context, tx Tx, id domain.MasterCardID) error
}

type masterCardRepo struct{ db *gorm.DB }

func NewMasterCardRepository(db *gorm.DB) MasterCardRepository { return &masterCardRepo{db: db} }

func (r *masterCardRepo) ListByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error) {
	return listByMasterCardgroup(r.db.WithContext(ctx), masterCardgroupID)
}

// Copy and merge transactions would otherwise need a second pooled connection.
func (r *masterCardRepo) ListByMasterCardgroupTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error) {
	return listByMasterCardgroup(tx.conn().WithContext(ctx), masterCardgroupID)
}

func listByMasterCardgroup(db *gorm.DB, masterCardgroupID domain.MasterCardgroupID) ([]*domain.MasterCard, error) {
	if masterCardgroupID == "" {
		return nil, nil
	}
	var rows []gormMasterCard
	if err := db.
		Where("master_cardgroup_id = ?", masterCardgroupID).
		Order("position ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: master card: list by master cardgroup")
	}
	out := make([]*domain.MasterCard, len(rows))
	for i := range rows {
		out[i] = masterCardToDomain(rows[i])
	}
	return out, nil
}

func (r *masterCardRepo) FindByID(ctx context.Context, id domain.MasterCardID) (*domain.MasterCard, error) {
	return findMasterCardByID(r.db.WithContext(ctx), id)
}

func findMasterCardByID(db *gorm.DB, id domain.MasterCardID) (*domain.MasterCard, error) {
	var row gormMasterCard
	err := db.Where("id = ?", id).Take(&row).Error
	if err != nil {
		// SQLSTATE 22P02 identifies an invalid ID only if no other client-controlled parameter can cause it.
		if errors.Is(err, gorm.ErrRecordNotFound) || pgInvalidTextRepresentation(err) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, "repository: master card: find by id")
	}
	return masterCardToDomain(row), nil
}

func masterCardsInGroup(db *gorm.DB, masterCardgroupID domain.MasterCardgroupID, search *string) *gorm.DB {
	base := db.Model(&gormMasterCard{}).Where("master_cards.master_cardgroup_id = ?", masterCardgroupID)

	if pattern, ok := searchLikePattern(search); ok {
		base = base.Where("(master_cards.front ILIKE ? OR master_cards.back ILIKE ?)", pattern, pattern)
	}
	return base
}

func (r *masterCardRepo) CountByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, search *string) (int64, error) {
	page := pageQuery[gormMasterCard, *domain.MasterCard]{
		count: masterCardsInGroup(r.db.WithContext(ctx), masterCardgroupID, search),
		wrap:  pageQueryWrap{count: "repository: master card: count page by master cardgroup"},
	}
	return page.total()
}

func (r *masterCardRepo) FindPageByMasterCardgroup(
	ctx context.Context,
	masterCardgroupID domain.MasterCardgroupID,
	after *MasterCardCursor,
	first int,
	search *string,
) ([]*domain.MasterCard, error) {
	var afterID *string
	if after != nil {
		afterID = &after.ID
	}
	page := pageQuery[gormMasterCard, *domain.MasterCard]{
		rows:    masterCardsInGroup(r.db.WithContext(ctx), masterCardgroupID, search),
		order:   MasterCardPageOrder,
		spec:    masterCardCursorSpec(after),
		afterID: afterID,
		toDomain: func(row gormMasterCard) (*domain.MasterCard, error) {
			return masterCardToDomain(row), nil
		},
		wrap: pageQueryWrap{
			cursor: "repository: master card: build cursor where",
			find:   "repository: master card: find page by master cardgroup",
		},
	}
	return page.window(first)
}

func masterCardCursorSpec(c *MasterCardCursor) cursorSpec {
	return cursorSpec{
		alias:      "master_cards",
		orderCol:   "master_cards." + MasterCardPageOrder.Key.column(),
		isIDOrder:  MasterCardPageOrder.Key == SortByID,
		fieldValue: func() (any, error) { return masterCardCursorFieldValue(c) },
	}
}

func masterCardCursorFieldValue(c *MasterCardCursor) (any, error) {
	if c.Position != nil {
		return *c.Position, nil
	}
	return nil, eris.New("repository: master card: cursor missing position column")
}

func (r *masterCardRepo) CreateTx(ctx context.Context, tx Tx, c *domain.MasterCard) error {
	if c.ID == "" {
		id, err := domain.NewID()
		if err != nil {
			return eris.Wrap(err, "repository: master card: create")
		}
		c.ID = domain.MasterCardID(id)
	}
	row := masterCardToRow(c)
	if err := tx.conn().WithContext(ctx).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "updated_at"}}}).
		Create(row).Error; err != nil {
		if classified := classifyCardWriteErr(err, masterCardsFrontIndex, classifyMasterCardDuplicateFront, classifyMasterCardFKError); classified != nil {
			return classified
		}
		return eris.Wrap(err, "repository: master card: create")
	}
	c.UpdatedAt = row.UpdatedAt
	return nil
}

// The front column uses citext, so comparisons ignore case.
func (r *masterCardRepo) FindByMasterCardgroupAndFront(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, front string) (*domain.MasterCard, error) {
	var row gormMasterCard
	err := r.db.WithContext(ctx).
		Where("master_cardgroup_id = ? AND front = ?", masterCardgroupID, front).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, "repository: master card: find by master cardgroup and front")
	}
	return masterCardToDomain(row), nil
}

func (r *masterCardRepo) UpdateTx(ctx context.Context, tx Tx, id domain.MasterCardID, patch MasterCardUpdate) (*domain.MasterCard, error) {
	db := tx.conn().WithContext(ctx)
	updates := map[string]any{}
	if patch.Front != nil {
		updates["front"] = string(*patch.Front)
	}
	if patch.Back != nil {
		updates["back"] = string(*patch.Back)
	}
	if len(updates) == 0 {
		return findMasterCardByID(db, id)
	}

	res := db.Model(&gormMasterCard{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		if classified := classifyCardWriteErr(res.Error, masterCardsFrontIndex, classifyMasterCardDuplicateFront); classified != nil {
			return nil, classified
		}
		return nil, eris.Wrap(res.Error, "repository: master card: update")
	}
	return refetchAfterUpdate(res.RowsAffected, ErrNotFound,
		func() (*domain.MasterCard, error) { return findMasterCardByID(db, id) }, "")
}

// GORM can omit an empty IN clause, risking a mass delete.
// Master decks are global and admin-owned, so deletion needs no owner filter.
func (r *masterCardRepo) DeleteManyTx(ctx context.Context, tx Tx, ids []domain.MasterCardID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := tx.conn().WithContext(ctx).Where("id IN ?", ids).Delete(&gormMasterCard{})
	if res.Error != nil {
		return 0, eris.Wrap(res.Error, "repository: master card: delete many")
	}
	return res.RowsAffected, nil
}

func (r *masterCardRepo) UpsertManyTx(ctx context.Context, tx Tx, cards []*domain.MasterCard) (UpsertManyTxResult, error) {
	return r.upsertManyTx(ctx, tx, cards, upsertOverwriteBackAndPosition)
}

func (r *masterCardRepo) UpsertManyKeepPositionTx(ctx context.Context, tx Tx, cards []*domain.MasterCard) (UpsertManyTxResult, error) {
	return r.upsertManyTx(ctx, tx, cards, upsertOverwriteBack)
}

func (r *masterCardRepo) upsertManyTx(ctx context.Context, tx Tx, cards []*domain.MasterCard, conflict upsertConflict) (UpsertManyTxResult, error) {
	rows := make([]upsertCardRow, len(cards))
	for i, c := range cards {
		rows[i] = upsertCardRow{
			ID:        string(c.ID),
			GroupID:   string(c.MasterCardgroupID),
			Front:     string(c.Front),
			Back:      string(c.Back),
			Position:  c.Position,
			CreatedAt: c.CreatedAt,
		}
	}
	res, err := upsertManyTx(ctx, tx, rows, "master_cards", "master_cardgroup_id", conflict)
	if err != nil {
		if classified := classifyCardWriteErr(err, masterCardsFrontIndex, classifyMasterCardFKError); classified != nil {
			return UpsertManyTxResult{}, classified
		}
		return UpsertManyTxResult{}, eris.Wrap(err, "repository: master card: upsert many")
	}
	return res, nil
}

func (r *masterCardRepo) ListFrontsByMasterCardgroupTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID) ([]string, error) {
	fronts, err := listFrontsByGroupTx(ctx, tx, string(masterCardgroupID), "master_cards", "master_cardgroup_id")
	if err != nil {
		return nil, eris.Wrap(err, "repository: master card: list fronts by master cardgroup")
	}
	return fronts, nil
}

func (r *masterCardRepo) DeleteByMasterCardgroupAndFrontsTx(ctx context.Context, tx Tx, masterCardgroupID domain.MasterCardgroupID, fronts []string) (int64, error) {
	affected, err := deleteByGroupAndFrontsTx(ctx, tx, string(masterCardgroupID), fronts, "master_cards", "master_cardgroup_id")
	if err != nil {
		return 0, eris.Wrap(err, "repository: master card: delete by master cardgroup and fronts")
	}
	return affected, nil
}

func (r *masterCardRepo) DeleteTx(ctx context.Context, tx Tx, id domain.MasterCardID) error {
	res := tx.conn().WithContext(ctx).Where("id = ?", id).Delete(&gormMasterCard{})
	if res.Error != nil {
		return eris.Wrap(res.Error, "repository: master card: delete")
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func masterCardToRow(c *domain.MasterCard) *gormMasterCard {
	return &gormMasterCard{
		ID:                string(c.ID),
		MasterCardgroupID: string(c.MasterCardgroupID),
		Front:             string(c.Front),
		Back:              string(c.Back),
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
		Position:          c.Position,
	}
}

func masterCardToDomain(row gormMasterCard) *domain.MasterCard {
	return &domain.MasterCard{
		ID:                domain.MasterCardID(row.ID),
		MasterCardgroupID: domain.MasterCardgroupID(row.MasterCardgroupID),
		CardFace: domain.CardFace{
			Front: domain.CardText(row.Front),
			Back:  domain.CardText(row.Back),
		},
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
		Position:  row.Position,
	}
}
