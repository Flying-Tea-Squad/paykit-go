package airtel

import (
	"context"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

const rateLimitProvider = "airtel"

// withRateLimitProvider tags ctx with the Airtel provider key so that a shared
// paykit.HTTPClient resolves its per-provider rate limiter. A caller-supplied
// rate-limit provider is preserved.
func withRateLimitProvider(ctx context.Context) context.Context {
	if _, ok := paykit.RateLimitProviderFromContext(ctx); ok {
		return ctx
	}
	return paykit.WithRateLimitProvider(ctx, rateLimitProvider)
}
