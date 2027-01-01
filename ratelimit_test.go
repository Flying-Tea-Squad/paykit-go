package paykit

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderRateLimiter_Selection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		defaultCfg   *RateLimitConfig
		providerCfgs map[string]RateLimitConfig
		ctxProvider  string
		requestURL   string
		wantLimited  bool
	}{
		{
			name:        "nil default and empty providers",
			requestURL:  "https://api.safaricom.co.ke/mpesa",
			wantLimited: false,
		},
		{
			name:        "zero requests per second disables limiter",
			defaultCfg:  &RateLimitConfig{RequestsPerSecond: 0, Burst: 5},
			requestURL:  "https://api.safaricom.co.ke/mpesa",
			wantLimited: false,
		},
		{
			name:        "negative requests per second disables limiter",
			defaultCfg:  &RateLimitConfig{RequestsPerSecond: -10, Burst: 5},
			requestURL:  "https://api.safaricom.co.ke/mpesa",
			wantLimited: false,
		},
		{
			name:        "NaN requests per second disables limiter",
			defaultCfg:  &RateLimitConfig{RequestsPerSecond: math.NaN(), Burst: 5},
			requestURL:  "https://api.safaricom.co.ke/mpesa",
			wantLimited: false,
		},
		{
			name:        "default limiter applies when positive",
			defaultCfg:  &RateLimitConfig{RequestsPerSecond: 10, Burst: 0},
			requestURL:  "https://api.safaricom.co.ke/mpesa",
			wantLimited: true,
		},
		{
			name: "context provider matches normalized key",
			providerCfgs: map[string]RateLimitConfig{
				"mpesa": {RequestsPerSecond: 5, Burst: 2},
			},
			ctxProvider: "  MPESA  ",
			requestURL:  "https://example.com/pay",
			wantLimited: true,
		},
		{
			name: "host with port matches exact key",
			providerCfgs: map[string]RateLimitConfig{
				"127.0.0.1:8080": {RequestsPerSecond: 5, Burst: 2},
			},
			requestURL:  "http://127.0.0.1:8080/pay",
			wantLimited: true,
		},
		{
			name: "hostname matches when port differs",
			providerCfgs: map[string]RateLimitConfig{
				"api.safaricom.co.ke": {RequestsPerSecond: 5, Burst: 2},
			},
			requestURL:  "https://api.safaricom.co.ke:8443/stkpush",
			wantLimited: true,
		},
		{
			name:       "provider override with zero disables default limiter",
			defaultCfg: &RateLimitConfig{RequestsPerSecond: 10, Burst: 1},
			providerCfgs: map[string]RateLimitConfig{
				"airtel": {RequestsPerSecond: 0, Burst: 1},
			},
			ctxProvider: "airtel",
			requestURL:  "https://openapi.airtel.africa/pay",
			wantLimited: false,
		},
		{
			name:       "unmatched provider falls back to default limiter",
			defaultCfg: &RateLimitConfig{RequestsPerSecond: 10, Burst: 1},
			providerCfgs: map[string]RateLimitConfig{
				"airtel": {RequestsPerSecond: 0, Burst: 1},
			},
			ctxProvider: "pesapal",
			requestURL:  "https://pay.pesapal.com/v3",
			wantLimited: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rl := newProviderRateLimiter(tt.defaultCfg, tt.providerCfgs)
			ctx := context.Background()
			if tt.ctxProvider != "" {
				ctx = WithRateLimitProvider(ctx, tt.ctxProvider)
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, tt.requestURL, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}

			limiter := rl.limiterForRequest(ctx, req)
			if (limiter != nil) != tt.wantLimited {
				t.Fatalf("limiter != nil is %v, want %v", limiter != nil, tt.wantLimited)
			}
		})
	}
}

func TestRateLimitProviderContext(t *testing.T) {
	t.Parallel()

	var nilCtx context.Context
	if p, ok := RateLimitProviderFromContext(nilCtx); ok || p != "" {
		t.Fatalf("expected empty provider for nil context, got %q (%v)", p, ok)
	}

	ctx := WithRateLimitProvider(nilCtx, "   ")
	if p, ok := RateLimitProviderFromContext(ctx); ok || p != "" {
		t.Fatalf("expected empty provider for blank input, got %q (%v)", p, ok)
	}

	ctx = WithRateLimitProvider(context.Background(), "  Mpesa ")
	p, ok := RateLimitProviderFromContext(ctx)
	if !ok || p != "mpesa" {
		t.Fatalf("expected (mpesa, true), got (%q, %v)", p, ok)
	}
}

func TestHTTPClient_RateLimit_NonBlockingBelowThreshold(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewHTTPClient(HTTPClientConfig{
		RateLimit: &RateLimitConfig{
			RequestsPerSecond: 1000,
			Burst:             5,
		},
	})
	client.SetTransport(server.Client().Transport)

	start := time.Now()
	for i := 0; i < 5; i++ {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		resp, err := client.Do(context.Background(), req)
		if err != nil {
			t.Fatalf("request %d failed: %v", i, err)
		}
		_ = resp.Body.Close()
	}
	elapsed := time.Since(start)

	if hits.Load() != 5 {
		t.Fatalf("expected 5 hits, got %d", hits.Load())
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("expected non-blocking burst within 200ms, took %v", elapsed)
	}
}

func TestHTTPClient_RateLimit_ClampingAndContextTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		rps            float64
		burst          int
		requests       int
		ctxTimeout     time.Duration
		cancelBefore   bool
		wantMinElapsed time.Duration
		wantErr        bool
		wantHits       int32
	}{
		{
			name:           "clamps rate above burst",
			rps:            25,
			burst:          1,
			requests:       4,
			ctxTimeout:     2 * time.Second,
			wantMinElapsed: 100 * time.Millisecond,
			wantErr:        false,
			wantHits:       4,
		},
		{
			name:       "returns error on context timeout before dial",
			rps:        1,
			burst:      1,
			requests:   2,
			ctxTimeout: 15 * time.Millisecond,
			wantErr:    true,
			wantHits:   1,
		},
		{
			name:         "returns context canceled before dial",
			rps:          10,
			burst:        1,
			requests:     1,
			cancelBefore: true,
			wantErr:      true,
			wantHits:     0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			client := NewHTTPClient(HTTPClientConfig{
				RateLimit: &RateLimitConfig{
					RequestsPerSecond: tt.rps,
					Burst:             tt.burst,
				},
			})
			client.SetTransport(server.Client().Transport)

			start := time.Now()
			var gotErr error
			for i := 0; i < tt.requests; i++ {
				ctx := context.Background()
				var cancel context.CancelFunc
				if tt.cancelBefore {
					ctx, cancel = context.WithCancel(ctx)
					cancel()
				} else if i < tt.burst {
					ctx, cancel = context.WithTimeout(ctx, 2*time.Second)
				} else if tt.ctxTimeout > 0 {
					ctx, cancel = context.WithTimeout(ctx, tt.ctxTimeout)
				} else {
					ctx, cancel = context.WithCancel(ctx)
				}

				req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
				if err != nil {
					cancel()
					t.Fatalf("new request: %v", err)
				}

				resp, err := client.Do(ctx, req)
				cancel()
				if err != nil {
					gotErr = err
					if tt.cancelBefore && !errors.Is(err, context.Canceled) {
						t.Fatalf("expected context.Canceled, got %v", err)
					}
					break
				}
				_ = resp.Body.Close()
			}
			elapsed := time.Since(start)

			if (gotErr != nil) != tt.wantErr {
				t.Fatalf("gotErr = %v, wantErr = %v", gotErr, tt.wantErr)
			}
			if hits.Load() != tt.wantHits {
				t.Fatalf("expected %d hits, got %d", tt.wantHits, hits.Load())
			}
			if tt.wantMinElapsed > 0 && elapsed < tt.wantMinElapsed {
				t.Fatalf("expected elapsed >= %v, got %v", tt.wantMinElapsed, elapsed)
			}
		})
	}
}

func TestHTTPClient_RateLimit_PerProviderIsolationAndConcurrency(t *testing.T) {
	t.Parallel()

	var mpesaHits atomic.Int32
	var airtelHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mpesa":
			mpesaHits.Add(1)
		case "/airtel":
			airtelHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	providerLimits := map[string]RateLimitConfig{
		"mpesa":  {RequestsPerSecond: 1, Burst: 1},
		"airtel": {RequestsPerSecond: 500, Burst: 10},
	}

	client := NewHTTPClient(HTTPClientConfig{
		ProviderRateLimits: providerLimits,
	})
	client.SetTransport(server.Client().Transport)

	providerLimits["airtel"] = RateLimitConfig{RequestsPerSecond: 1, Burst: 1}

	mpesaCtx := WithRateLimitProvider(context.Background(), "mpesa")
	req1, _ := http.NewRequestWithContext(mpesaCtx, http.MethodGet, server.URL+"/mpesa", nil)
	resp1, err := client.Do(mpesaCtx, req1)
	if err != nil {
		t.Fatalf("first mpesa request failed: %v", err)
	}
	_ = resp1.Body.Close()

	shortCtx, cancel := context.WithTimeout(mpesaCtx, 15*time.Millisecond)
	defer cancel()
	req2, _ := http.NewRequestWithContext(shortCtx, http.MethodGet, server.URL+"/mpesa", nil)
	if _, err := client.Do(shortCtx, req2); err == nil {
		t.Fatal("expected second mpesa request to fail due to exhausted bucket and short timeout")
	}

	const workers = 10
	var wg sync.WaitGroup
	wg.Add(workers)
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			ctx := WithRateLimitProvider(context.Background(), "airtel")
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/airtel", nil)
			if err != nil {
				errCh <- err
				return
			}
			resp, err := client.Do(ctx, req)
			if err != nil {
				errCh <- err
				return
			}
			_ = resp.Body.Close()
		}()
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent airtel request failed: %v", err)
	}
	if mpesaHits.Load() != 1 {
		t.Fatalf("expected 1 mpesa hit, got %d", mpesaHits.Load())
	}
	if airtelHits.Load() != workers {
		t.Fatalf("expected %d airtel hits, got %d", workers, airtelHits.Load())
	}
}

func TestHTTPClient_RateLimit_ConcurrentClamping(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewHTTPClient(HTTPClientConfig{
		RateLimit: &RateLimitConfig{
			RequestsPerSecond: 20,
			Burst:             2,
		},
	})
	client.SetTransport(server.Client().Transport)

	const totalRequests = 6
	var wg sync.WaitGroup
	wg.Add(totalRequests)
	errCh := make(chan error, totalRequests)

	start := time.Now()
	for i := 0; i < totalRequests; i++ {
		go func() {
			defer wg.Done()
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
			if err != nil {
				errCh <- err
				return
			}
			resp, err := client.Do(context.Background(), req)
			if err != nil {
				errCh <- err
				return
			}
			_ = resp.Body.Close()
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent request failed: %v", err)
	}
	if hits.Load() != totalRequests {
		t.Fatalf("expected %d hits, got %d", totalRequests, hits.Load())
	}
	if elapsed < 150*time.Millisecond {
		t.Fatalf("expected concurrent rate clamping >= 150ms for 6 requests at 20 rps (burst 2), got %v", elapsed)
	}
}
