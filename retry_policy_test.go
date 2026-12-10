package paykit

import (
	"context"
	"net/http"
	"net/http/httptest"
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
		delay := calculateRetryDelay(policy, attempt)
		if delay < policy.MinDelay || delay > policy.MaxDelay {
			t.Fatalf("attempt %d delay %s outside [%s, %s]", attempt, delay, policy.MinDelay, policy.MaxDelay)
		}
	}

	if got := calculateRetryDelay(RetryPolicy{InitialDelay: 10 * time.Millisecond, MinDelay: 20 * time.Millisecond}, 1); got != 20*time.Millisecond {
		t.Fatalf("minimum floor not applied: got %s", got)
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
