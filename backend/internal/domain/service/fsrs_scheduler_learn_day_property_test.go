package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
)

func TestFSRSScheduler_Apply_Property_DependsOnlyOnLearnDays(t *testing.T) {
	t.Parallel()
	scheduler := NewFSRSScheduler()
	rapid.Check(t, func(t *rapid.T) {
		in := genFSRSInput().Draw(t, "in")
		start := domain.StartOfLearnDay(in.now)
		end := domain.EndOfLearnDay(in.now).Add(-time.Nanosecond)
		for rating := domain.RatingAgain; rating <= domain.RatingEasy; rating++ {
			want := scheduler.Apply(in.state, rating, in.now)
			for _, instant := range []time.Time{start, end} {
				require.Equal(t, domain.LearnDayKey(in.now), domain.LearnDayKey(instant))
				got := scheduler.Apply(in.state, rating, instant)
				require.Equal(t, want.Stability, got.Stability)
				require.Equal(t, want.Difficulty, got.Difficulty)
				require.Equal(t, want.ScheduledDays, got.ScheduledDays)
				require.Equal(t, want.Due.Sub(want.LastReview), got.Due.Sub(got.LastReview))
			}
		}
	})
}
