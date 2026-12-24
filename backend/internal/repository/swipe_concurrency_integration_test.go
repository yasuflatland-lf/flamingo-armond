package repository_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

type observingSwipeReader struct {
	repository.UserCardFSRSRepository
	seen *domain.UserCardFSRS
}

func (r *observingSwipeReader) FindByUserAndCardIDsTx(ctx context.Context, tx repository.Tx, userID string, ids []string) (map[string]*domain.UserCardFSRS, error) {
	rows, err := r.UserCardFSRSRepository.FindByUserAndCardIDsTx(ctx, tx, userID, ids)
	if len(ids) == 1 {
		r.seen = rows[ids[0]]
	}
	return rows, err
}

func TestSwipe_ConcurrentReviewsOfOneCard_RecordsOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	review := swipeReviewFixture(t, ctx)
	sr := review.Record
	review.Schedule.State.Reps = 1
	review.Schedule.State.Due = sr.ReviewedAt.Add(48 * time.Hour)
	ctx = auth.ContextWithUser(ctx, &auth.AuthUser{Sub: string(sr.UserID)})
	db := testDB.GORM
	cards := repository.NewCardRepository(db)
	records := repository.NewSwipeRecordRepository(db)
	first := db.WithContext(ctx).Begin()
	require.NoError(t, first.Error)
	defer first.Rollback()
	_, err := cards.LockSwipeTargetTx(ctx, repository.NewTxForTest(first), sr.CardID, sr.CardgroupID, sr.UserID)
	require.NoError(t, err)
	var pid int
	require.NoError(t, first.Raw("SELECT pg_backend_pid()").Row().Scan(&pid))

	reader := &observingSwipeReader{UserCardFSRSRepository: repository.NewUserCardFSRSRepository(db)}
	uc := usecase.NewSwipeUsecase(repository.NewTxRunner(db), cards, repository.NewCardgroupRepository(db), records, nil, reader, slog.Default())
	type result struct {
		out usecase.HandleSwipeOutcome
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := uc.HandleSwipe(ctx, usecase.HandleSwipeInput{CardID: strings.ToUpper(string(sr.CardID)), CardgroupID: string(sr.CardgroupID), Rating: int(domain.RatingEasy)})
		done <- result{out, err}
	}()
	require.Eventually(t, func() bool {
		var blocked bool
		err := db.WithContext(ctx).Raw("SELECT EXISTS (SELECT FROM pg_stat_activity WHERE ? = ANY(pg_blocking_pids(pid)))", pid).Row().Scan(&blocked)
		return err == nil && blocked
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, records.SaveReviewTx(ctx, repository.NewTxForTest(first), review))
	require.NoError(t, first.Commit().Error)
	select {
	case second := <-done:
		require.NoError(t, second.err)
		require.NotNil(t, second.out.Swipe)
		require.Equal(t, string(sr.CardID), second.out.Swipe.CardID)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.NotNil(t, reader.seen)
	require.Equal(t, 1, reader.seen.State.Reps)
	require.True(t, reader.seen.State.LastReview.Equal(sr.ReviewedAt))
	require.True(t, reader.seen.State.Due.Equal(review.Schedule.State.Due))
	var count int64
	require.NoError(t, db.Table("swipe_records").Where("card_id = ?", sr.CardID).Count(&count).Error)
	require.Equal(t, int64(1), count)
}
