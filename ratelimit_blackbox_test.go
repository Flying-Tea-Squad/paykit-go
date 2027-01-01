package paykit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
)

func TestHTTPClient_RateLimit_RetryWaitsForEachAttempt(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		RateLimit: &paykit.RateLimitConfig{RequestsPerSecond: 2, Burst: 1},
	})
	client.SetTransport(server.Client().Transport)

	start := time.Now()
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("client.Do() error = %v", err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK || hits.Load() != 2 {
		t.Fatalf("status/hits = %d/%d, want 200/2", resp.StatusCode, hits.Load())
	}
	if elapsed := time.Since(start); elapsed < 450*time.Millisecond {
		t.Fatalf("retry sequence took %v; expected the retry to wait for its rate-limit token", elapsed)
	}
}

func TestHTTPClient_RateLimit_RetryWaitErrorKeepsPreviousRequestError(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		RateLimit: &paykit.RateLimitConfig{RequestsPerSecond: 1, Burst: 1},
	})
	client.SetTransport(roundTripperFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("dial failed")
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://provider.test/pay", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Do(ctx, req)
	if err == nil {
		t.Fatal("client.Do() succeeded; expected retry rate-limit wait to fail")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("client.Do() error = %v, want context.DeadlineExceeded", err)
	}
	if !strings.Contains(err.Error(), "previous request error:") || !strings.Contains(err.Error(), "dial failed") {
		t.Fatalf("client.Do() error = %v, want previous request error preserved", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("transport calls = %d, want 1", got)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestHTTPClient_RateLimit_HostAndHostnameMatching(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"host", "hostname"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			url, err := http.NewRequest(http.MethodGet, server.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			providerKey := url.URL.Host
			if key == "hostname" {
				providerKey = url.URL.Hostname()
			}
			client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
				ProviderRateLimits: map[string]paykit.RateLimitConfig{
					providerKey: {RequestsPerSecond: 1, Burst: 1},
				},
			})
			client.SetTransport(server.Client().Transport)

			first, _ := http.NewRequest(http.MethodGet, server.URL, nil)
			resp, err := client.Do(context.Background(), first)
			if err != nil {
				t.Fatalf("first request: %v", err)
			}
			_ = resp.Body.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			second, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
			if resp, err := client.Do(ctx, second); err == nil {
				_ = resp.Body.Close()
				t.Fatal("second request passed; expected provider limiter to apply")
			}
			if got := hits.Load(); got != 1 {
				t.Fatalf("server hits = %d, want 1", got)
			}
		})
	}
}

func TestHTTPClient_RateLimit_ProviderCanDisableDefault(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		RateLimit: &paykit.RateLimitConfig{RequestsPerSecond: 0.1, Burst: 1},
		ProviderRateLimits: map[string]paykit.RateLimitConfig{
			"unlimited-provider": {RequestsPerSecond: 0, Burst: 1},
		},
	})
	client.SetTransport(server.Client().Transport)
	ctx := paykit.WithRateLimitProvider(context.Background(), "unlimited-provider")

	for i := 0; i < 2; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(ctx, req)
		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
		_ = resp.Body.Close()
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("server hits = %d, want 2", got)
	}
}

func TestHTTPClient_RateLimit_NegativeBurstDefaultsToOne(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		RateLimit: &paykit.RateLimitConfig{RequestsPerSecond: 1, Burst: -1},
	})
	client.SetTransport(server.Client().Transport)

	first, _ := http.NewRequest(http.MethodGet, server.URL, nil)
	resp, err := client.Do(context.Background(), first)
	if err != nil {
		t.Fatalf("first request: %v", err)
	}
	_ = resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	second, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if resp, err := client.Do(ctx, second); err == nil {
		_ = resp.Body.Close()
		t.Fatal("second request passed; negative burst should default to one")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("server hits = %d, want 1", got)
	}
}

func TestHTTPClient_RateLimit_DeadlineRejectionWrapsDeadlineExceeded(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		RateLimit: &paykit.RateLimitConfig{RequestsPerSecond: 1, Burst: 1},
	})
	client.SetTransport(server.Client().Transport)

	first, _ := http.NewRequest(http.MethodGet, server.URL, nil)
	resp, err := client.Do(context.Background(), first)
	if err != nil {
		t.Fatalf("first request: %v", err)
	}
	_ = resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	second, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if resp, err := client.Do(ctx, second); err == nil {
		_ = resp.Body.Close()
		t.Fatal("second request passed; expected limiter deadline rejection")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("client.Do() error = %v, want context.DeadlineExceeded", err)
	}
}
