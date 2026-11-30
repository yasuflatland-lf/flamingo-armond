package repository_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/repository"
)

func newEmptyPingRepo(t *testing.T) repository.PingRecordRepository {
	t.Helper()
	clearRows := func() {
		require.NoError(t, testDB.GORM.Exec("DELETE FROM ping_records").Error)
	}
	clearRows()
	t.Cleanup(clearRows)
	return repository.NewPingRecordRepository(testDB.GORM)
}

func requireSinglePingRecord(t *testing.T) time.Time {
	t.Helper()
	var count int64
	require.NoError(t, testDB.GORM.Raw("SELECT count(*) FROM public.ping_records").Scan(&count).Error)
	require.EqualValues(t, 1, count)
	var row struct {
		ID        string
		CreatedAt time.Time
	}
	require.NoError(t, testDB.GORM.Raw("SELECT id, created_at FROM public.ping_records").Scan(&row).Error)
	require.Equal(t, "00000000-0000-0000-0000-000000000001", row.ID)
	return row.CreatedAt
}

func TestPingRecord_Touch_InsertsThenUpdates(t *testing.T) {
	repo := newEmptyPingRepo(t)
	inserted, err := repo.Touch(t.Context())
	require.NoError(t, err)
	require.True(t, inserted)
	first := requireSinglePingRecord(t)

	inserted, err = repo.Touch(t.Context())
	require.NoError(t, err)
	require.False(t, inserted)
	require.False(t, requireSinglePingRecord(t).Before(first))
}

func TestPingRecord_Touch_PurgesLegacyRows(t *testing.T) {
	repo := newEmptyPingRepo(t)
	for range 2 {
		require.NoError(t, testDB.GORM.Exec("INSERT INTO public.ping_records DEFAULT VALUES").Error)
	}
	inserted, err := repo.Touch(t.Context())
	require.NoError(t, err)
	require.True(t, inserted)
	requireSinglePingRecord(t)
}

func TestPingRecord_Touch_ConcurrentCallsLeaveOneRow(t *testing.T) {
	repo := newEmptyPingRepo(t)
	ctx := t.Context()
	start := make(chan struct{})
	var wg sync.WaitGroup
	var inserts atomic.Int32
	for range 8 {
		wg.Go(func() {
			<-start
			inserted, err := repo.Touch(ctx)
			if err != nil {
				t.Errorf("Touch: %v", err)
				return
			}
			if inserted {
				inserts.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	require.EqualValues(t, 1, inserts.Load())
	requireSinglePingRecord(t)
}
