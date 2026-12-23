package notion

import (
	"math"
	"net/http"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"
)

func TestRetryDelay_Property_IntegerHeaderIsSecondsCappedAtMax(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		seconds := rapid.OneOf(rapid.Int64Range(0, 86400), rapid.Int64Range(86401, math.MaxInt64)).Draw(t, "seconds")
		status := rapid.OneOf(rapid.Just(429), rapid.IntRange(500, 599)).Draw(t, "status")
		attempt := rapid.Int().Draw(t, "attempt")
		res := &http.Response{
			StatusCode: status,
			Header:     http.Header{"Retry-After": {strconv.FormatInt(seconds, 10)}},
		}
		want := time.Duration(min(seconds, 86400)) * time.Second
		if got := retryDelay(res, attempt); got != want {
			t.Fatalf("delay = %v, want %v", got, want)
		}
	})
}

// Hide testing.T.Deadline from rapid because it panics inside synctest.
type bubbleTB struct{ testing.TB }

func TestRetryDelay_Property_FutureDateHeaderIsTimeRemaining(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		rapid.Check(bubbleTB{t}, func(t *rapid.T) {
			status := rapid.OneOf(rapid.Just(429), rapid.IntRange(500, 599)).Draw(t, "status")
			attempt := rapid.Int().Draw(t, "attempt")
			d := time.Duration(rapid.IntRange(2, 3600).Draw(t, "seconds")) * time.Second
			header := time.Now().UTC().Add(d).Format(http.TimeFormat)
			res := &http.Response{StatusCode: status, Header: http.Header{"Retry-After": {header}}}
			if got := retryDelay(res, attempt); got <= d-time.Second || got > d {
				t.Fatalf("delay = %v, want (%v, %v]", got, d-time.Second, d)
			}
		})
	})
}

func TestRetryDelay_Property_UnusableHeaderEqualsNoHeader(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		rapid.Check(bubbleTB{t}, func(t *rapid.T) {
			status := rapid.OneOf(rapid.Just(429), rapid.IntRange(500, 599)).Draw(t, "status")
			attempt := rapid.Int().Draw(t, "attempt")
			header := rapid.OneOf(
				rapid.Map(rapid.IntRange(-1000000, -1), strconv.Itoa),
				rapid.Map(rapid.IntRange(1, 3600), func(seconds int) string {
					return time.Now().UTC().Add(-time.Duration(seconds) * time.Second).Format(http.TimeFormat)
				}),
				rapid.StringMatching(`[a-z]{1,10}`),
			).Draw(t, "header")
			res := &http.Response{StatusCode: status}
			want := retryDelay(res, attempt)
			res.Header = http.Header{"Retry-After": {header}}
			if got := retryDelay(res, attempt); got != want {
				t.Fatalf("delay with header %q = %v, without header = %v", header, got, want)
			}
		})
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
