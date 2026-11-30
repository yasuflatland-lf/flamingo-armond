package repository

import (
	"context"
	"database/sql"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"
)

const keepAlivePingRecordID = "00000000-0000-0000-0000-000000000001"

// PingRecordRepository maintains the keep-alive row in public.ping_records.
// Its created_at column records the time of the last ping.
type PingRecordRepository interface {
	// Touch upserts the single keep-alive row in one statement and reports
	// whether it was inserted (true) or updated (false). Every call writes.
	Touch(ctx context.Context) (inserted bool, err error)
}

type pingRecordRepo struct{ db *gorm.DB }

func NewPingRecordRepository(db *gorm.DB) PingRecordRepository {
	return &pingRecordRepo{db: db}
}

func (r *pingRecordRepo) Touch(ctx context.Context) (bool, error) {
	const query = `
WITH purge AS (
    DELETE FROM public.ping_records WHERE id <> $1
)
INSERT INTO public.ping_records (id, created_at) VALUES ($1, now())
ON CONFLICT (id) DO UPDATE SET created_at = EXCLUDED.created_at
RETURNING (xmax = 0) AS inserted`
	var row struct {
		Inserted bool `gorm:"column:inserted"`
	}
	result := r.db.WithContext(ctx).Raw(query, keepAlivePingRecordID).Scan(&row)
	err := result.Error
	if err == nil && result.RowsAffected == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		return false, eris.Wrap(err, "repository: ping_record touch")
	}
	return row.Inserted, nil
}
