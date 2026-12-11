package paykit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryPolicyBackoffBounds(t *testing.T) {
	policy := RetryPolicy{
		InitialDelay: 100 * time.Millisecond,
		MinDelay:     25 * time.Millisecond,
		MaxDelay:     150 * time.Millisecond,
	}
	for attempt := 1; attempt <= 8; attempt++ {
		upper := policy.InitialDelay * time.Duration(1<<uint(attempt-1))
		if upper > policy.MaxDelay {
			upper = policy.MaxDelay
		}
		seen := map[time.Duration]bool{}
		for sample := 0; sample < 100; sample++ {
			delay := calculateRetryDelay(policy, attempt)
			if delay < policy.MinDelay || delay > upper {
				t.Fatalf("attempt %d delay %s outside [%s, %s]", attempt, delay, policy.MinDelay, upper)
			}
			seen[delay] = true
		}
		if upper > policy.MinDelay && len(seen) < 2 {
			t.Fatalf("attempt %d jitter did not vary: %v", attempt, seen)
		}
	}

	if got := calculateRetryDelay(RetryPolicy{InitialDelay: 10 * time.Millisecond, MinDelay: 20 * time.Millisecond}, 1); got != 20*time.Millisecond {
		t.Fatalf("minimum floor not applied: got %s", got)
	}
}

func TestRetryPolicyCopiesStatusesAndClampsInvalidBounds(t *testing.T) {
	codes := []int{http.StatusBadGateway}
	c := NewHTTPClient(HTTPClientConfig{RetryPolicy: &RetryPolicy{InitialDelay: time.Millisecond, MinDelay: -1, MaxDelay: time.Microsecond, MaxAttempts: 1, RetryableStatusCodes: codes}})
	codes[0] = http.StatusServiceUnavailable
	if c.retryPolicy.RetryableStatusCodes[0] != http.StatusBadGateway {
		t.Fatal("status slice was not copied")
	}
	if c.retryPolicy.MinDelay > c.retryPolicy.MaxDelay {
		t.Fatal("invalid delay bounds were not normalized")
	}
	if c.retryPolicy.MaxAttempts != 1 {
		t.Fatalf("MaxAttempts=1 changed: %d", c.retryPolicy.MaxAttempts)
	}
}

func TestRetryPolicyRetryableStatusCodes(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := NewHTTPClient(HTTPClientConfig{
		RetryPolicy: &RetryPolicy{
			InitialDelay:         time.Nanosecond,
			MinDelay:             time.Nanosecond,
			MaxDelay:             time.Nanosecond,
			MaxAttempts:          4,
			RetryableStatusCodes: []int{http.StatusBadGateway},
		},
	})
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got := attempts.Load(); got != 1 {
		t.Fatalf("503 is not configured as retryable; got %d attempts", got)
	}
}

func TestRetryPolicyStatusFiltering(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		configured []int
		want       int
	}{
		{"configured positive", http.StatusBadGateway, []int{http.StatusBadGateway}, 2},
		{"custom excludes 503", http.StatusServiceUnavailable, []int{http.StatusBadGateway}, 1},
		{"custom excludes 429", http.StatusTooManyRequests, []int{http.StatusBadGateway}, 1},
		{"default 503", http.StatusServiceUnavailable, nil, 2},
		{"default 429", http.StatusTooManyRequests, nil, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(tc.status) }))
			defer s.Close()
			c := NewHTTPClient(HTTPClientConfig{RetryPolicy: &RetryPolicy{InitialDelay: time.Nanosecond, MinDelay: time.Nanosecond, MaxDelay: time.Nanosecond, MaxAttempts: 2, RetryableStatusCodes: tc.configured}})
			r, _ := http.NewRequest(http.MethodGet, s.URL, nil)
			resp, err := c.Do(context.Background(), r)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if got := int(calls.Load()); got != tc.want {
				t.Fatalf("got %d attempts, want %d", got, tc.want)
			}
		})
	}
}

func TestRetryPolicyBackoffCancellationAndConcurrentClient(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer s.Close()
	c := NewHTTPClient(HTTPClientConfig{RetryPolicy: &RetryPolicy{InitialDelay: time.Second, MinDelay: time.Second, MaxDelay: time.Second, MaxAttempts: 3}})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { r, _ := http.NewRequest(http.MethodGet, s.URL, nil); _, err := c.Do(ctx, r); done <- err }()
	for calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("expected cancellation during backoff")
	}
	const workers = 8
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			r, _ := http.NewRequest(http.MethodGet, s.URL, nil)
			resp, err := c.Do(context.Background(), r)
			if err != nil {
				t.Error(err)
				return
			}
			_ = resp.Body.Close()
		}()
	}
	wg.Wait()
}
