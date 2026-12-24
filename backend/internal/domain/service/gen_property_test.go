package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
)

func drawUniform(t *rapid.T, label string, n int64) int64 {
	if n <= 0 {
		panic("drawUniform requires a positive bound")
	}
	var v int64
	for _, bit := range rapid.SliceOfN(rapid.Bool(), 62, 62).Draw(t, label) {
		v <<= 1
		if bit {
			v++
		}
	}
	return v % n
}

func drawInstant(t *rapid.T, label string) time.Time {
	day := drawUniform(t, label+".day", 36525)
	date := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(day))
	start := domain.StartOfLearnDay(date)
	if drawUniform(t, label+".boundary", 4) == 0 {
		offsets := []time.Duration{
			-time.Second, -time.Microsecond, -time.Nanosecond, 0,
			time.Nanosecond, time.Microsecond, time.Second,
		}
		return start.Add(offsets[drawUniform(t, label+".offset", int64(len(offsets)))])
	}
	return start.Add(time.Duration(drawUniform(t, label+".ns", int64(24*time.Hour))))
}

func TestDrawUniform_Property_InRange(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.SampledFrom([]int64{1, 2, 7, 36525, int64(24 * time.Hour)}).Draw(t, "n")
		v := drawUniform(t, "v", n)
		require.GreaterOrEqual(t, v, int64(0))
		require.Less(t, v, n)
	})
}

func TestDrawInstant_Property_SpreadsOverDaysAndBoundaries(t *testing.T) {
	t.Parallel()
	lower := time.Date(1999, 12, 31, 23, 59, 59, 0, time.UTC)
	upper := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	var total, nearBoundary, beforeBoundary, secondHalf, since2050 int
	rapid.Check(t, func(t *rapid.T) {
		for range 8 {
			instant := drawInstant(t, "instant")
			require.False(t, instant.Before(lower))
			require.True(t, instant.Before(upper))
			total++
			elapsed := instant.Sub(domain.StartOfLearnDay(instant))
			if elapsed <= time.Second || elapsed >= 24*time.Hour-time.Second {
				nearBoundary++
			}
			if elapsed >= 24*time.Hour-time.Second {
				beforeBoundary++
			}
			if elapsed >= 12*time.Hour {
				secondHalf++
			}
			if instant.Year() >= 2050 {
				since2050++
			}
		}
	})
	require.GreaterOrEqual(t, nearBoundary*100, total*10, "within one second of a boundary")
	require.GreaterOrEqual(t, beforeBoundary*100, total*3, "within one second before a boundary")
	require.GreaterOrEqual(t, secondHalf*100, total*20, "second half of the learning day")
	require.GreaterOrEqual(t, since2050*100, total*30, "year 2050 or later")
}
