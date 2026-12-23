package notion

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRetryAfterRoundTripperRetries429ThenSucceeds(t *testing.T) {
	t.Parallel()

	attempts := 0
	var slept []time.Duration
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	client := &http.Client{Transport: NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3,
		MaxElapsed:  5 * time.Second,
		Transport:   srv.Client().Transport,
		Sleep: func(_ context.Context, d time.Duration) error {
			slept = append(slept, d)
			return nil
		},
	})}
	res, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if len(slept) != 1 || slept[0] != time.Second {
		t.Fatalf("slept = %v, want [1s]", slept)
	}
}

func TestRetryAfterRoundTripperStopsAtMaxElapsed(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	client := &http.Client{Transport: NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3,
		MaxElapsed:  time.Second,
		Transport:   srv.Client().Transport,
		Sleep: func(_ context.Context, _ time.Duration) error {
			t.Fatal("sleep must not run when max elapsed is exceeded")
			return nil
		},
	})}
	_, err := client.Get(srv.URL)
	if !errors.Is(err, ErrRetryElapsed) {
		t.Fatalf("err = %v, want ErrRetryElapsed", err)
	}
}

func TestRetryAfterRoundTripperHugeRetryAfterStopsAtMaxElapsed(t *testing.T) {
	t.Parallel()

	stub := &recordingRoundTripper{
		statuses: []int{http.StatusTooManyRequests},
		header:   http.Header{"Retry-After": {"9223372037"}},
	}
	rt := NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3,
		MaxElapsed:  time.Second,
		Transport:   stub,
		Sleep: func(_ context.Context, d time.Duration) error {
			t.Errorf("unexpected sleep of %v", d)
			return nil
		},
	})
	req, err := http.NewRequest(http.MethodGet, "https://api.notion.com/", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	_, err = rt.RoundTrip(req)
	if !errors.Is(err, ErrRetryElapsed) {
		t.Errorf("err = %v, want ErrRetryElapsed", err)
	}
	if stub.idx != 1 {
		t.Errorf("transport calls = %d, want 1", stub.idx)
	}
}

func TestRetryAfterRoundTripperStopsAtMaxAttempts(t *testing.T) {
	t.Parallel()

	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	client := &http.Client{Transport: NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 2,
		MaxElapsed:  5 * time.Second,
		Transport:   srv.Client().Transport,
		Sleep: func(_ context.Context, _ time.Duration) error {
			return nil
		},
	})}
	_, err := client.Get(srv.URL)
	if !errors.Is(err, ErrRetryAttempts) {
		t.Fatalf("err = %v, want ErrRetryAttempts", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

type recordingRoundTripper struct {
	header   http.Header
	statuses []int
	bodies   [][]byte
	idx      int
}

func (s *recordingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		body = b
	}
	s.bodies = append(s.bodies, body)

	status := http.StatusOK
	if s.idx < len(s.statuses) {
		status = s.statuses[s.idx]
	}
	s.idx++
	return &http.Response{
		StatusCode: status,
		Header:     s.header.Clone(),
		Body:       io.NopCloser(bytes.NewReader(nil)),
	}, nil
}

func TestRetryAfterRoundTripperRewindsRequestBodyOnRetry(t *testing.T) {
	t.Parallel()

	const payload = `{"children":[{"type":"paragraph","paragraph":{"rich_text":[]}}]}`
	stub := &recordingRoundTripper{statuses: []int{http.StatusTooManyRequests, http.StatusOK}}

	req, err := http.NewRequest(
		http.MethodPatch,
		"https://api.notion.com/v1/blocks/block-id/children",
		bytes.NewBufferString(payload),
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	rt := NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3,
		MaxElapsed:  5 * time.Second,
		Transport:   stub,
		Sleep: func(_ context.Context, _ time.Duration) error {
			return nil
		},
	})

	res, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if len(stub.bodies) != 2 {
		t.Fatalf("attempts = %d, want 2", len(stub.bodies))
	}
	if got := string(stub.bodies[1]); got != payload {
		t.Fatalf("attempt 2 body = %q, want full payload %q", got, payload)
	}
}

func TestRetryAfterRoundTripperRetries5xxWithFallback(t *testing.T) {
	t.Parallel()

	attempts := 0
	var slept []time.Duration
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	client := &http.Client{Transport: NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 2,
		MaxElapsed:  5 * time.Second,
		Transport:   srv.Client().Transport,
		Sleep: func(_ context.Context, d time.Duration) error {
			slept = append(slept, d)
			return nil
		},
	})}
	res, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if len(slept) != 1 || slept[0] != time.Second {
		t.Fatalf("slept = %v, want [1s]", slept)
	}
}

func TestRetryAfterRoundTripperSurfacesResponseForNonRewindableBody(t *testing.T) {
	t.Parallel()

	stub := &recordingRoundTripper{statuses: []int{http.StatusTooManyRequests}}

	req, err := http.NewRequest(
		http.MethodPatch,
		"https://api.notion.com/v1/blocks/block-id/children",
		nil,
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Body = io.NopCloser(strings.NewReader("x"))
	req.GetBody = nil

	rt := NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3,
		MaxElapsed:  5 * time.Second,
		Transport:   stub,
		Sleep: func(_ context.Context, _ time.Duration) error {
			t.Fatal("sleep must not run when the body cannot be rewound")
			return nil
		},
	})

	res, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: unexpected error %v", err)
	}
	if res == nil {
		t.Fatal("RoundTrip: response must be surfaced, got nil")
	}
	if res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", res.StatusCode)
	}
	if len(stub.bodies) != 1 {
		t.Fatalf("transport invocations = %d, want 1 (no retry)", len(stub.bodies))
	}
}

func TestRetryAfterRoundTripperGetBodyErrorWraps(t *testing.T) {
	t.Parallel()

	const payload = `{"children":[]}`
	stub := &recordingRoundTripper{statuses: []int{http.StatusTooManyRequests}}

	req, err := http.NewRequest(
		http.MethodPatch,
		"https://api.notion.com/v1/blocks/block-id/children",
		bytes.NewBuffer([]byte(payload)),
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	wantErr := errors.New("rewind boom")
	req.GetBody = func() (io.ReadCloser, error) {
		return nil, wantErr
	}

	rt := NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3,
		MaxElapsed:  5 * time.Second,
		Transport:   stub,
		Sleep: func(_ context.Context, _ time.Duration) error {
			return nil
		},
	})

	res, err := rt.RoundTrip(req)
	if err == nil {
		t.Fatalf("RoundTrip: expected error, got response %v", res)
	}
	if !strings.Contains(err.Error(), "notion: rewind request body") {
		t.Fatalf("err = %q, want it to contain %q", err.Error(), "notion: rewind request body")
	}
}

func TestRetryAfterRoundTripperDoesNotRetryClientErrors(t *testing.T) {
	t.Parallel()
	for _, code := range []int{400, 401, 404} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			stub := &recordingRoundTripper{statuses: []int{code}}
			rt := NewRetryAfterRoundTripper(RetryConfig{
				MaxAttempts: 3, MaxElapsed: time.Hour, Transport: stub,
				Sleep: func(context.Context, time.Duration) error {
					t.Fatal("unexpected sleep")
					return nil
				},
			})
			req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := rt.RoundTrip(req)
			if err != nil {
				t.Fatalf("RoundTrip: %v", err)
			}
			defer res.Body.Close()
			if res.StatusCode != code || stub.idx != 1 {
				t.Fatalf("got status %d after %d calls, want %d after one call", res.StatusCode, stub.idx, code)
			}
		})
	}
}

func TestRetryAfterRoundTripperStopsWhenSleepIsCancelled(t *testing.T) {
	t.Parallel()
	stub := &recordingRoundTripper{statuses: []int{http.StatusServiceUnavailable}}
	rt := NewRetryAfterRoundTripper(RetryConfig{
		MaxAttempts: 3, MaxElapsed: time.Hour, Transport: stub,
		Sleep: func(context.Context, time.Duration) error { return context.Canceled },
	})
	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rt.RoundTrip(req)
	if !errors.Is(err, context.Canceled) || stub.idx != 1 {
		t.Fatalf("got %v after %d calls, want context.Canceled after one call", err, stub.idx)
	}
}

type unavailableTransport struct{ calls int }

func (s *unavailableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	s.calls++
	return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody}, nil
}

func TestRetryAfterRoundTripperDefaultsToFiveAttempts(t *testing.T) {
	t.Parallel()
	stub := &unavailableTransport{}
	rt := NewRetryAfterRoundTripper(RetryConfig{
		MaxElapsed: time.Hour,
		Transport:  stub,
		Sleep:      func(context.Context, time.Duration) error { return nil },
	})
	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rt.RoundTrip(req)
	if !errors.Is(err, ErrRetryAttempts) || stub.calls != 5 {
		t.Fatalf("got %v after %d calls, want ErrRetryAttempts after five calls", err, stub.calls)
	}
}
