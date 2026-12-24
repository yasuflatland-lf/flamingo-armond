package service

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
)

func genFSRSInput() *rapid.Generator[fsrsInput] {
	return rapid.Custom(func(t *rapid.T) fsrsInput {
		stability := rapid.OneOf(
			rapid.Map(rapid.Float64Range(math.Log(domain.MinStability), math.Log(domain.MaxStability)), math.Exp),
			rapid.SampledFrom([]float64{domain.MinStability, domain.MaxStability, domain.NewCardStability}),
		).Draw(t, "stability")
		last := drawInstant(t, "last")
		var now time.Time
		switch drawUniform(t, "clock", 4) {
		case 0:
			now = last.Add(time.Duration(drawUniform(t, "withinHours", int64(3*time.Hour)+1)))
		case 1:
			now = last.Add(-time.Nanosecond - time.Duration(drawUniform(t, "backward", int64(time.Hour))))
		case 2:
			now = last.Add(time.Duration(drawUniform(t, "elapsed", int64(800*24*time.Hour)+1)))
		case 3:
			days := 1 + drawUniform(t, "days", 800)
			start := domain.StartOfLearnDay(last).AddDate(0, 0, int(days))
			offsets := []time.Duration{-time.Nanosecond, 0, time.Nanosecond}
			now = start.Add(offsets[drawUniform(t, "offset", int64(len(offsets)))])
		}
		return fsrsInput{
			state: domain.FSRSState{
				Due:           last.Add(time.Duration(drawUniform(t, "due", int64(400*24*time.Hour)+1))),
				Stability:     stability,
				Difficulty:    rapid.Float64Range(domain.MinDifficulty, domain.MaxDifficulty).Draw(t, "difficulty"),
				ScheduledDays: rapid.IntRange(0, 400).Draw(t, "scheduledDays"),
				Reps:          rapid.IntRange(0, 5000).Draw(t, "reps"),
				Lapses:        rapid.IntRange(0, 5000).Draw(t, "lapses"),
				Phase:         domain.FSRSPhase(rapid.IntRange(0, 3).Draw(t, "phase")),
				LastReview:    last,
			},
			now: now,
		}
	})
}

type fsrsInput struct {
	state domain.FSRSState
	now   time.Time
}

func TestFSRSScheduler_Apply_Property_Laws(t *testing.T) {
	t.Parallel()
	s := NewFSRSScheduler()
	rapid.Check(t, func(t *rapid.T) {
		in := genFSRSInput().Draw(t, "in")
		effNow := in.now
		if effNow.Before(in.state.LastReview) {
			effNow = in.state.LastReview
		}
		var out [domain.RatingEasy + 1]domain.FSRSState
		for r := domain.RatingAgain; r <= domain.RatingEasy; r++ {
			o := s.Apply(in.state, r, in.now)
			out[r] = o
			require.True(t, domain.IsValidStability(o.Stability), "rating %d: %+v", r, o)
			require.True(t, domain.IsValidDifficulty(o.Difficulty), "rating %d: %+v", r, o)
			require.Equal(t, domain.FSRSPhaseReview, o.Phase)
			require.Equal(t, in.state.Reps+1, o.Reps)
			require.True(t, o.LastReview.Equal(effNow))
			require.GreaterOrEqual(t, o.Due.Sub(effNow), 24*time.Hour)
			require.LessOrEqual(t, o.ScheduledDays, domain.MaxReviewIntervalDays)
			require.LessOrEqual(t, o.Due.Sub(effNow), domain.MaxReviewIntervalDays*24*time.Hour)
		}
		require.Equal(t, out[domain.RatingGood], out[domain.RatingEasy])
		require.Equal(t, 1, out[domain.RatingAgain].ScheduledDays)
		require.True(t, out[domain.RatingAgain].Due.Equal(effNow.Add(24*time.Hour)))
		for r := domain.RatingHard; r < domain.RatingEasy; r++ {
			require.LessOrEqual(t, out[r].Stability, out[r+1].Stability, "stability rating %d vs %d", r, r+1)
			require.False(t, out[r].Due.After(out[r+1].Due), "due rating %d vs %d", r, r+1)
		}
		if in.state.Phase != domain.FSRSPhaseNew {
			require.LessOrEqual(t, out[domain.RatingAgain].Stability, out[domain.RatingHard].Stability)
		}
	})
}
