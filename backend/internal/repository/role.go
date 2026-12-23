package repository

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"backend/internal/domain"
)

var (
	errUserNotFoundBase = errors.New("repository: user not found")
	errRoleNotFoundBase = errors.New("repository: role not found")

	ErrUserNotFound  = errors.Join(errUserNotFoundBase, ErrNotFound)
	ErrRoleNotFound  = errors.Join(errRoleNotFoundBase, ErrNotFound)
	ErrRoleDuplicate = errors.New("repository: role already exists")
)

type gormRole struct {
	ID   string `gorm:"column:id;primaryKey;type:uuid"`
	Name string `gorm:"column:name"`
}

func (gormRole) TableName() string { return "roles" }

type RoleRepository interface {
	FindByID(ctx context.Context, id string) (*domain.Role, error)
	FindByIDForUpdateTx(ctx context.Context, tx Tx, id string) (*domain.Role, error)

	// The self-demotion check needs role names to stay stable until the user_roles write.
	FindByIDsTx(ctx context.Context, tx Tx, ids []string) (map[string]*domain.Role, error)
	CreateTx(ctx context.Context, tx Tx, role *domain.Role) error
	UpdateTx(ctx context.Context, tx Tx, id string, name domain.RoleName) (*domain.Role, error)

	// The user_roles foreign key specifies ON DELETE CASCADE.
	DeleteTx(ctx context.Context, tx Tx, id string) error
	ListAll(ctx context.Context) ([]*domain.Role, error)
}

type roleRepo struct{ db *gorm.DB }

func NewRoleRepository(db *gorm.DB) RoleRepository { return &roleRepo{db: db} }

func (r *roleRepo) FindByID(ctx context.Context, id string) (*domain.Role, error) {
	return findRoleByID(r.db.WithContext(ctx), id)
}

func (r *roleRepo) FindByIDForUpdateTx(ctx context.Context, tx Tx, id string) (*domain.Role, error) {
	return findRoleByID(tx.conn().WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}), id)
}

func findRoleByID(db *gorm.DB, id string) (*domain.Role, error) {
	var row gormRole
	err := db.Where("id = ?", id).Take(&row).Error
	if err != nil {
		// SQLSTATE 22P02 identifies a bad ID only if no other client input can cause it.
		if errors.Is(err, gorm.ErrRecordNotFound) || pgInvalidTextRepresentation(err) {
			return nil, ErrRoleNotFound
		}
		return nil, eris.Wrap(err, "repository: find role by id")
	}
	return roleToDomain(row), nil
}

func (r *roleRepo) FindByIDsTx(ctx context.Context, tx Tx, ids []string) (map[string]*domain.Role, error) {
	if tx == nil {
		return nil, eris.New("repository: find roles by ids tx is nil")
	}
	return findRolesByIDs(ctx, tx.conn(), ids)
}

func findRolesByIDs(ctx context.Context, db *gorm.DB, ids []string) (map[string]*domain.Role, error) {
	// One malformed ID would abort the entire IN query and discard valid matches.
	canonicalIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if isCanonicalUUID(id) {
			canonicalIDs = append(canonicalIDs, id)
		}
	}
	if len(canonicalIDs) == 0 {
		return map[string]*domain.Role{}, nil
	}
	q := db.WithContext(ctx).Where("id IN ?", canonicalIDs).Clauses(clause.Locking{Strength: "UPDATE"})
	var rows []gormRole
	if err := q.Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: find roles by ids")
	}
	out := make(map[string]*domain.Role, len(rows))
	for i := range rows {
		role := roleToDomain(rows[i])
		out[role.ID] = role
	}
	return out, nil
}

func (r *roleRepo) CreateTx(ctx context.Context, tx Tx, role *domain.Role) error {
	if role == nil || role.ID == "" {
		return eris.New("repository: role: create: role id is required")
	}
	row := gormRole{ID: role.ID, Name: string(role.Name)}
	if err := tx.conn().WithContext(ctx).Create(&row).Error; err != nil {
		if classified := classifyRoleNameDuplicate(err); classified != nil {
			return classified
		}
		return eris.Wrap(err, "repository: role: create")
	}
	return nil
}

func (r *roleRepo) UpdateTx(ctx context.Context, tx Tx, id string, name domain.RoleName) (*domain.Role, error) {
	res := tx.conn().WithContext(ctx).
		Model(&gormRole{}).
		Where("id = ?", id).
		Updates(map[string]any{"name": name})
	if res.Error != nil {
		if classified := classifyRoleNameDuplicate(res.Error); classified != nil {
			return nil, classified
		}
		// SQLSTATE 22P02 identifies a bad ID only if no other client input can cause it.
		if pgInvalidTextRepresentation(res.Error) {
			return nil, ErrRoleNotFound
		}
		return nil, eris.Wrap(res.Error, "repository: role: update")
	}
	return refetchAfterUpdate(res.RowsAffected, ErrRoleNotFound,
		func() (*domain.Role, error) { return findRoleByID(tx.conn().WithContext(ctx), id) },
		"repository: role: update: find after update")
}

func (r *roleRepo) DeleteTx(ctx context.Context, tx Tx, id string) error {
	result := tx.conn().WithContext(ctx).Where("id = ?", id).Delete(&gormRole{})
	if result.Error != nil {
		// SQLSTATE 22P02 identifies a bad ID only if no other client input can cause it.
		if pgInvalidTextRepresentation(result.Error) {
			return ErrRoleNotFound
		}
		return eris.Wrap(result.Error, "repository: role: delete")
	}
	if result.RowsAffected == 0 {
		return ErrRoleNotFound
	}
	return nil
}

func classifyRoleNameDuplicate(err error) error {
	if pgConstraintViolation(err, "23505", "name") {
		return ErrRoleDuplicate
	}
	return nil
}

// Isolating classification lets tests simulate a foreign key violation without a database race.
func classifyFKError(err error) error {
	if pgConstraintViolation(err, "23503", "user_id") {
		return ErrUserNotFound
	}
	if pgConstraintViolation(err, "23503", "role_id") {
		return ErrRoleNotFound
	}
	return nil
}

func (r *roleRepo) ListAll(ctx context.Context) ([]*domain.Role, error) {
	var rows []gormRole
	if err := r.db.WithContext(ctx).Order("name ASC").Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: role: list all")
	}
	out := make([]*domain.Role, len(rows))
	for i := range rows {
		out[i] = roleToDomain(rows[i])
	}
	return out, nil
}

func roleToDomain(g gormRole) *domain.Role {
	return &domain.Role{
		ID:   g.ID,
		Name: domain.RoleName(g.Name),
	}
}
