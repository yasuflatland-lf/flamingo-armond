package notion

import (
	"math"
	"net/http"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestRetryDelay_Property_BoundedAndNonNegative(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		seconds := rapid.Int64Range(0, math.MaxInt64).Draw(t, "seconds")
		status := rapid.OneOf(rapid.Just(429), rapid.IntRange(500, 599)).Draw(t, "status")
		attempt := rapid.Int().Draw(t, "attempt")
		res := &http.Response{
			StatusCode: status,
			Header:     http.Header{"Retry-After": {strconv.FormatInt(seconds, 10)}},
		}
		if d := retryDelay(res, attempt); d < 0 || d > maxRetryDelay {
			t.Fatalf("delay = %v, want [0, %v]", d, maxRetryDelay)
		}
	})
}

func TestRetryDelay_Property_BackoffMonotoneAndCapped(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		first := rapid.IntRange(1, math.MaxInt).Draw(t, "first")
		last := rapid.IntRange(first, math.MaxInt).Draw(t, "last")
		res := &http.Response{StatusCode: rapid.IntRange(500, 599).Draw(t, "status")}
		a, b := retryDelay(res, first), retryDelay(res, last)
		if a < backoffBase || a > b || b > maxBackoffDelay {
			t.Fatalf("attempts %d and %d: want %v <= %v <= %v <= %v", first, last, backoffBase, a, b, maxBackoffDelay)
		}
	})
}

func TestRetryDelay_BackoffShiftConstantsAgree(t *testing.T) {
	t.Parallel()

	if backoffBase<<maxBackoffShift < maxBackoffDelay || backoffBase<<(maxBackoffShift-1) >= maxBackoffDelay {
		t.Fatalf("shift %d must be the smallest that raises %v to at least %v", maxBackoffShift, backoffBase, maxBackoffDelay)
	}
}

func TestRetryDelay_OverflowBoundaries(t *testing.T) {
	t.Parallel()

	future := time.Date(9999, time.January, 1, 0, 0, 0, 0, time.UTC).UTC().Format(http.TimeFormat)
	for _, tc := range []struct {
		name    string
		header  string
		status  int
		attempt int
		want    time.Duration
	}{
		{"ordinary_seconds", "30", 503, 1, 30 * time.Second},
		{"exact_cap", "86400", 503, 1, 24 * time.Hour},
		{"above_cap", "86401", 503, 1, 24 * time.Hour},
		{"last_whole_second_before_overflow", "9223372036", 503, 1, 24 * time.Hour},
		{"first_overflowing_second", "9223372037", 503, 1, 24 * time.Hour},
		{"large_power_of_two", "18014398509481984", 503, 1, 24 * time.Hour},
		{"integer_out_of_range_429", "99999999999999999999", 429, 3, time.Second},
		{"integer_out_of_range_503", "99999999999999999999", 503, 3, 4 * time.Second},
		{"year_9999", future, 503, 1, 24 * time.Hour},
		{"attempt_1", "", 503, 1, time.Second},
		{"attempt_2", "", 503, 2, 2 * time.Second},
		{"attempt_3", "", 503, 3, 4 * time.Second},
		{"attempt_4", "", 503, 4, 5 * time.Second},
		{"attempt_34", "", 503, 34, 5 * time.Second},
		{"attempt_35", "", 503, 35, 5 * time.Second},
		{"attempt_36", "", 503, 36, 5 * time.Second},
		{"attempt_37", "", 503, 37, 5 * time.Second},
		{"attempt_39", "", 503, 39, 5 * time.Second},
		{"attempt_63", "", 503, 63, 5 * time.Second},
		{"attempt_64", "", 503, 64, 5 * time.Second},
		{"attempt_65", "", 503, 65, 5 * time.Second},
		{"attempt_max_int", "", 503, math.MaxInt, 5 * time.Second},
		{"attempt_0", "", 503, 0, time.Second},
		{"attempt_-1", "", 503, -1, time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &http.Response{StatusCode: tc.status}
			if tc.header != "" {
				res.Header = http.Header{"Retry-After": {tc.header}}
			}
			if got := retryDelay(res, tc.attempt); got != tc.want {
				t.Errorf("delay = %v, want %v", got, tc.want)
			}
		})
	}
}
