package paykit

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"

	"golang.org/x/time/rate"
)

type rateLimitProviderContextKey struct{}

// RateLimitConfig configures a token bucket rate limit for HTTPClient.
type RateLimitConfig struct {
	// RequestsPerSecond is the sustained request rate. Values less than or equal
	// to zero or NaN disable the limiter; positive infinity is unlimited.
	RequestsPerSecond float64
	// Burst is the maximum number of requests allowed at once. Values less than
	// or equal to zero default to one.
	Burst int
}

// WithRateLimitProvider adds a normalized provider name to ctx for rate limit
// selection. The name is trimmed and lowercased; a blank name leaves ctx unchanged.
func WithRateLimitProvider(ctx context.Context, provider string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	normalized := normalizeProviderKey(provider)
	if normalized == "" {
		return ctx
	}
	return context.WithValue(ctx, rateLimitProviderContextKey{}, normalized)
}

// RateLimitProviderFromContext returns the normalized provider name stored in ctx.
// It reports false when ctx is nil or no non-blank provider name was stored.
func RateLimitProviderFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	provider, ok := ctx.Value(rateLimitProviderContextKey{}).(string)
	if !ok || provider == "" {
		return "", false
	}
	return provider, true
}

type providerRateLimiter struct {
	defaultLimiter *rate.Limiter
	providerCfgs   map[string]RateLimitConfig
	limiters       map[string]*rate.Limiter
}

func newProviderRateLimiter(defaultCfg *RateLimitConfig, providerCfgs map[string]RateLimitConfig) *providerRateLimiter {
	var defaultLimiter *rate.Limiter
	if defaultCfg != nil {
		defaultLimiter = newTokenBucketLimiter(*defaultCfg)
	}

	var normalizedCfgs map[string]RateLimitConfig
	var limiters map[string]*rate.Limiter
	if len(providerCfgs) > 0 {
		normalizedCfgs = make(map[string]RateLimitConfig, len(providerCfgs))
		limiters = make(map[string]*rate.Limiter, len(providerCfgs))
		for rawKey, cfg := range providerCfgs {
			key := normalizeProviderKey(rawKey)
			if key == "" {
				continue
			}
			normalizedCfgs[key] = cfg
			if limiter := newTokenBucketLimiter(cfg); limiter != nil {
				limiters[key] = limiter
			}
		}
	}

	if defaultLimiter == nil && len(normalizedCfgs) == 0 {
		return nil
	}

	return &providerRateLimiter{
		defaultLimiter: defaultLimiter,
		providerCfgs:   normalizedCfgs,
		limiters:       limiters,
	}
}

func newTokenBucketLimiter(cfg RateLimitConfig) *rate.Limiter {
	if math.IsNaN(cfg.RequestsPerSecond) || cfg.RequestsPerSecond <= 0 {
		return nil
	}
	burst := cfg.Burst
	if burst <= 0 {
		burst = 1
	}
	return rate.NewLimiter(rate.Limit(cfg.RequestsPerSecond), burst)
}

func normalizeProviderKey(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}

func (r *providerRateLimiter) limiterForRequest(ctx context.Context, req *http.Request) *rate.Limiter {
	if r == nil {
		return nil
	}

	if provider, ok := RateLimitProviderFromContext(ctx); ok {
		if _, configured := r.providerCfgs[provider]; configured {
			return r.limiters[provider]
		}
	}

	if req != nil && req.URL != nil {
		host := normalizeProviderKey(req.URL.Host)
		if host != "" {
			if _, configured := r.providerCfgs[host]; configured {
				return r.limiters[host]
			}
		}
		hostname := normalizeProviderKey(req.URL.Hostname())
		if hostname != "" && hostname != host {
			if _, configured := r.providerCfgs[hostname]; configured {
				return r.limiters[hostname]
			}
		}
	}

	return r.defaultLimiter
}

func (r *providerRateLimiter) wait(ctx context.Context, req *http.Request) error {
	limiter := r.limiterForRequest(ctx, req)
	if limiter == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := limiter.Wait(ctx); err != nil {
		// rate.Limiter may reject a wait that cannot fit before the deadline
		// without setting ctx.Err(). Preserve the standard timeout identity.
		if ctx.Err() == nil {
			return fmt.Errorf("paykit: rate limit wait: %w: %v", context.DeadlineExceeded, err)
		}
		return fmt.Errorf("paykit: rate limit wait: %w", err)
	}
	return nil
}
