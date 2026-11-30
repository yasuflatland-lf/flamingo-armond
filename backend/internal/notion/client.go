package notion

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/rotisserie/eris"
)

var (
	ErrRetryElapsed  = errors.New("notion: retry-after max elapsed exceeded")
	ErrRetryAttempts = errors.New("notion: retry attempts exceeded")
)

// defaultMaxElapsed bounds the cumulative Notion retry wait per request. It is
// deliberately kept below the server's 30s WriteTimeout so a slow sync surfaces
// a deliverable error response instead of a write-deadline connection reset.
// Operators may raise it via NOTION_MAX_ELAPSED, but the notion-sync handler
// independently caps the whole sync with a request-context deadline below the
// write timeout.
const defaultMaxElapsed = 20 * time.Second

type RetryConfig struct {
	MaxAttempts int
	MaxElapsed  time.Duration
	Transport   http.RoundTripper
	Logger      *slog.Logger
	Sleep       func(context.Context, time.Duration) error
}

func NewHTTPClient(cfg RetryConfig) *http.Client {
	return &http.Client{Transport: NewRetryAfterRoundTripper(cfg)}
}

func NewRetryAfterRoundTripper(cfg RetryConfig) http.RoundTripper {
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 5
	}
	if cfg.MaxElapsed <= 0 {
		cfg.MaxElapsed = defaultMaxElapsed
	}
	if cfg.Transport == nil {
		cfg.Transport = http.DefaultTransport
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleepContext
	}
	return &retryAfterRoundTripper{cfg: cfg}
}

type retryAfterRoundTripper struct {
	cfg RetryConfig
}

func (rt *retryAfterRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	for attempt := 1; ; attempt++ {
		res, err := rt.cfg.Transport.RoundTrip(req)
		if err != nil {
			return nil, eris.Wrap(err, "notion: round trip")
		}
		if !shouldRetryStatus(res.StatusCode) {
			return res, nil
		}
		if attempt >= rt.cfg.MaxAttempts {
			discardAndClose(res.Body)
			return nil, eris.Wrap(ErrRetryAttempts, "notion: retry request")
		}

		wait := retryDelay(res, attempt)
		if rt.cfg.Logger != nil {
			rt.cfg.Logger.WarnContext(req.Context(), "notion: retrying request",
				"attempt", attempt,
				"notion_status", res.StatusCode,
				"retry_after_s", wait.Seconds(),
			)
		}
		discardAndClose(res.Body)

		// Rewind the request body so the next RoundTrip re-sends the full
		// payload. http.NewRequest sets GetBody for bytes.Buffer / bytes.Reader
		// / strings.Reader bodies, which covers every notionapi-built request.
		// Without this, a write request's body is consumed on attempt 1 and the
		// retry sends content-length: N with 0 bytes, which Notion rejects.
		if req.Body != nil {
			if req.GetBody == nil {
				return res, nil // non-rewindable body: do not retry, surface the response
			}
			body, err := req.GetBody()
			if err != nil {
				return nil, eris.Wrap(err, "notion: rewind request body")
			}
			req.Body = body
		}

		if time.Since(start)+wait > rt.cfg.MaxElapsed {
			return nil, eris.Wrap(ErrRetryElapsed, "notion: retry request")
		}
		if err := rt.cfg.Sleep(req.Context(), wait); err != nil {
			return nil, eris.Wrap(err, "notion: sleep interrupted")
		}
	}
}

func shouldRetryStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// maxRetryDelay caps any single retry wait, including a server-supplied
// Retry-After. It sits far above any request deadline (the sync handler caps
// the whole sync at 25s), so a capped wait still trips MaxElapsed, and far
// below the int64 nanosecond range, so time.Since(start)+wait cannot overflow.
const maxRetryDelay = 24 * time.Hour

// backoffBase, maxBackoffDelay and maxBackoffShift define the fallback
// exponential backoff 2^(attempt-1) * backoffBase capped at maxBackoffDelay.
// maxBackoffShift is the smallest k with backoffBase<<k >= maxBackoffDelay, so
// clamping the shift before shifting never changes a capped result.
const (
	backoffBase     = time.Second
	maxBackoffDelay = 5 * time.Second
	maxBackoffShift = 3
)

// retryDelay honours a usable Retry-After header (seconds or HTTP-date).
// Without one, it returns one second for 429 or capped exponential backoff
// otherwise. The returned delay d satisfies 0 <= d <= maxRetryDelay.
func retryDelay(res *http.Response, attempt int) time.Duration {
	if res != nil {
		if h := res.Header.Get("Retry-After"); h != "" {
			if sec, err := strconv.Atoi(h); err == nil && sec >= 0 {
				if sec > int(maxRetryDelay/time.Second) {
					return maxRetryDelay
				}
				return time.Duration(sec) * time.Second
			}
			if t, err := http.ParseTime(h); err == nil {
				if d := time.Until(t); d > 0 {
					return min(d, maxRetryDelay)
				}
			}
		}
		if res.StatusCode == http.StatusTooManyRequests {
			return time.Second
		}
	}
	attempt = max(attempt, 1)
	shift := min(attempt-1, maxBackoffShift)
	return min(backoffBase<<shift, maxBackoffDelay)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func discardAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, body)
	_ = body.Close()
}
