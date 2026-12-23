package repository

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"backend/internal/domain"
)

type gormUserRole struct {
	UserID string `gorm:"column:user_id;primaryKey;type:uuid"`
	RoleID string `gorm:"column:role_id;primaryKey;type:uuid"`
}

func (gormUserRole) TableName() string { return "user_roles" }

type gormUserRoleJoinRow struct {
	UserID string `gorm:"column:user_id"`
	ID     string `gorm:"column:id"`
	Name   string `gorm:"column:name"`
}

type UserRoleRepository interface {
	HasRole(ctx context.Context, userID string, roleName domain.RoleName) (bool, error)

	// A promotion after an unlocked membership check can bypass the last-admin guard.
	HasRoleTx(ctx context.Context, tx Tx, userID string, roleName domain.RoleName) (bool, error)

	SetUserRolesTx(ctx context.Context, tx Tx, userID string, roleIDs []string) error

	ListByUserIDs(ctx context.Context, userIDs []string) (map[string][]*domain.Role, error)

	CountAdmins(ctx context.Context) (int64, error)

	CountAdminsTx(ctx context.Context, tx Tx) (int64, error)

	// Demotions touch disjoint rows, so two transactions can each count two admins and remove both.
	AcquireAdminRoleLockTx(ctx context.Context, tx Tx) error
}

type userRoleRepo struct{ db *gorm.DB }

func NewUserRoleRepository(db *gorm.DB) UserRoleRepository {
	return &userRoleRepo{db: db}
}

func (r *userRoleRepo) HasRole(ctx context.Context, userID string, roleName domain.RoleName) (bool, error) {
	return hasRoleOn(ctx, r.db, userID, roleName)
}

func (r *userRoleRepo) HasRoleTx(ctx context.Context, tx Tx, userID string, roleName domain.RoleName) (bool, error) {
	if tx == nil {
		return false, eris.New("repository: user role: has role tx is nil")
	}
	return hasRoleOn(ctx, tx.conn(), userID, roleName)
}

func hasRoleOn(ctx context.Context, db *gorm.DB, userID string, roleName domain.RoleName) (bool, error) {
	var count int64
	err := db.WithContext(ctx).
		Table("user_roles").
		Joins("JOIN roles ON roles.id = user_roles.role_id").
		Where("user_roles.user_id = ? AND roles.name = ?", userID, roleName).
		Count(&count).Error
	if err != nil {
		// SQLSTATE 22P02 is ambiguous if another client-controlled parameter can fail to parse.
		if pgInvalidTextRepresentation(err) {
			return false, ErrUserNotFound
		}
		return false, eris.Wrap(err, "repository: check user role")
	}
	return count > 0, nil
}

func requireExistsOn(ctx context.Context, db *gorm.DB, table, id, wrap string, notFound error) error {
	var count int64
	if err := db.WithContext(ctx).
		Table(table).
		Where("id = ?", id).
		Count(&count).Error; err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		// SQLSTATE 22P02 is ambiguous if another client-controlled parameter can fail to parse.
		if pgInvalidTextRepresentation(err) {
			return notFound
		}
		return eris.Wrap(err, wrap)
	}
	if count == 0 {
		return notFound
	}
	return nil
}

func (r *userRoleRepo) SetUserRolesTx(ctx context.Context, tx Tx, userID string, roleIDs []string) error {
	if tx == nil {
		return eris.New("repository: user role: set tx is nil")
	}
	if err := requireExistsOn(ctx, tx.conn(), "users", userID, "repository: user role: set: check user", ErrUserNotFound); err != nil {
		return err
	}

	for _, roleID := range roleIDs {
		// Postgres uuid_in accepts braced and hyphenless UUIDs that findRolesByIDs rejects.
		if !isCanonicalUUID(roleID) {
			return ErrRoleNotFound
		}
	}

	q := tx.conn().WithContext(ctx).Where("user_id = ?", userID)
	if len(roleIDs) > 0 {
		q = q.Where("role_id NOT IN ?", roleIDs)
	}
	if err := q.Delete(&gormUserRole{}).Error; err != nil {
		return eris.Wrap(err, "repository: user role: set: delete removed roles")
	}

	if len(roleIDs) == 0 {
		return nil
	}
	rows := make([]gormUserRole, 0, len(roleIDs))
	for _, roleID := range roleIDs {
		rows = append(rows, gormUserRole{UserID: userID, RoleID: roleID})
	}
	if err := tx.conn().WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&rows).Error; err != nil {
		if classified := classifyFKError(err); classified != nil {
			return classified
		}
		return eris.Wrap(err, "repository: user role: set: insert roles")
	}
	return nil
}

func (r *userRoleRepo) ListByUserIDs(ctx context.Context, userIDs []string) (map[string][]*domain.Role, error) {
	// GORM can drop an empty IN clause and scan the entire table.
	if len(userIDs) == 0 {
		return map[string][]*domain.Role{}, nil
	}

	var rows []gormUserRoleJoinRow
	err := r.db.WithContext(ctx).
		Table("user_roles").
		Select("user_roles.user_id AS user_id, roles.id AS id, roles.name AS name").
		Joins("JOIN roles ON roles.id = user_roles.role_id").
		Where("user_roles.user_id IN ?", userIDs).
		Order("roles.name ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, eris.Wrap(err, "repository: user role: list by user ids")
	}

	out := make(map[string][]*domain.Role, len(rows))
	for i := range rows {
		out[rows[i].UserID] = append(out[rows[i].UserID], &domain.Role{
			ID:   rows[i].ID,
			Name: domain.RoleName(rows[i].Name),
		})
	}
	return out, nil
}

func (r *userRoleRepo) CountAdmins(ctx context.Context) (int64, error) {
	return countAdminsOn(ctx, r.db)
}

func (r *userRoleRepo) CountAdminsTx(ctx context.Context, tx Tx) (int64, error) {
	if tx == nil {
		return 0, eris.New("repository: user role: count admins tx is nil")
	}
	return countAdminsOn(ctx, tx.conn())
}

func countAdminsOn(ctx context.Context, db *gorm.DB) (int64, error) {
	var n int64
	err := db.WithContext(ctx).
		Table("user_roles").
		Joins("JOIN roles ON roles.id = user_roles.role_id").
		Where("roles.name = ?", domain.AdminRoleName).
		Count(&n).Error
	if err != nil {
		return 0, eris.Wrap(err, "repository: user role: count admins")
	}
	return n, nil
}

// A separate lock namespace avoids contention with unrelated callers.
const adminRoleLockNamespace = "user_roles"

func (r *userRoleRepo) AcquireAdminRoleLockTx(ctx context.Context, tx Tx) error {
	if tx == nil {
		return eris.New("repository: user role: acquire admin role lock tx is nil")
	}
	if err := tx.conn().WithContext(ctx).Exec(
		"SELECT pg_advisory_xact_lock(hashtext(?), hashtext(?))",
		adminRoleLockNamespace, string(domain.AdminRoleName),
	).Error; err != nil {
		return eris.Wrap(err, "repository: user role: acquire admin role lock")
	}
	return nil
}
