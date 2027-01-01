package paykit

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const instrumentationName = "github.com/Flying-Tea-Squad/paykit-go"

// IdempotencyPolicy controls how HTTPClient handles missing Idempotency-Key headers
// on mutating HTTP requests (POST, PUT, PATCH, DELETE).
type IdempotencyPolicy int

const (
	// IdempotencyPolicyRequire mandates that mutating requests provide an Idempotency-Key header;
	// requests lacking a key return ErrMissingIdempotencyKeySentinel immediately without sending.
	// This is the default policy for financial transaction safety.
	IdempotencyPolicyRequire IdempotencyPolicy = iota

	// IdempotencyPolicyAutoGenerate automatically generates a cryptographically secure UUIDv4
	// for mutating requests if no Idempotency-Key header was supplied.
	IdempotencyPolicyAutoGenerate

	// IdempotencyPolicyOptional allows mutating requests to proceed without an Idempotency-Key header,
	// but disables automatic retries for that request to prevent duplicate operations.
	IdempotencyPolicyOptional
)

const (
	defaultConnectionTimeout  = 10 * time.Second
	defaultRequestTimeout     = 30 * time.Second
	defaultRetryBaseDelay     = 100 * time.Millisecond
	defaultMaxRetryAfterDelay = 60 * time.Second
	defaultMaxAttempts        = 3
	defaultRetryMinDelay      = 80 * time.Millisecond
	defaultRetryMaxDelay      = 60 * time.Second
	headerIdempotencyKey      = "Idempotency-Key"
)

// RetryPolicy configures backoff delays and which HTTP responses may be retried.
// MaxAttempts includes the initial request. An empty RetryableStatusCodes uses
// the default policy of retrying 429 and 5xx responses.
type RetryPolicy struct {
	// InitialDelay is the uncapped delay for the first retry.
	InitialDelay time.Duration
	// MinDelay is the lower bound applied after jitter.
	MinDelay time.Duration
	// MaxDelay caps the exponential backoff and any Retry-After delay.
	MaxDelay time.Duration
	// MaxAttempts is the total number of attempts, including the initial request.
	MaxAttempts int
	// RetryableStatusCodes replaces the default retryable HTTP status set when non-empty.
	RetryableStatusCodes []int
}

// HTTPClientConfig configures the shared transport client.
type HTTPClientConfig struct {
	// ConnectionTimeout specifies the maximum duration waiting for a network dial to complete.
	// Defaults to 10 seconds.
	ConnectionTimeout time.Duration

	// RequestTimeout specifies a time limit for requests made by this client.
	// Defaults to 30 seconds.
	RequestTimeout time.Duration

	// TLSConfig contains custom TLS client configuration. It is cloned to prevent concurrent mutations.
	TLSConfig *tls.Config

	// Logger is an optional structured logger. When provided, debug details of request/response attempts are recorded.
	Logger *slog.Logger

	// DumpWriter is an optional writer to which full wire dumps of requests and responses will be written.
	DumpWriter io.Writer

	// Scrubber is an optional sensitive data scrubber. When nil, NewHTTPClient defaults
	// to NewDefaultScrubber() to prevent leakage of credentials and PII in wire dumps and logs.
	Scrubber Scrubber

	// RetryBaseDelay is the initial backoff delay between retry attempts.
	// Defaults to 100 milliseconds. RetryPolicy.InitialDelay takes precedence when set.
	RetryBaseDelay time.Duration

	// MaxAttempts is the maximum number of attempts (initial attempt + retries) for retryable operations.
	// Values greater than 3 are clamped to 3. Defaults to 3. RetryPolicy.MaxAttempts
	// can be used when a larger retry budget is required.
	MaxAttempts int

	// RetryPolicy configures exponential backoff, jitter bounds, and retryable status codes.
	// When nil, the legacy fields above are used with default jitter and status behavior.
	RetryPolicy *RetryPolicy

	// IdempotencyPolicy specifies the handling strategy for mutating requests missing an Idempotency-Key header.
	// Defaults to IdempotencyPolicyRequire.
	IdempotencyPolicy IdempotencyPolicy

	// AllowMutatingRetries explicitly permits automated exponential backoff retries on mutating
	// HTTP methods (POST, PUT, PATCH, DELETE) when idempotent headers or 5xx/network errors occur.
	//
	// FINANCIAL SAFETY WARNING:
	// Most payment networks and aggregators (including Safaricom Daraja) do not natively deduplicate
	// transactions based on an arbitrary Idempotency-Key HTTP header. Enabling this flag against such
	// gateways may result in duplicate charges or disbursements if requests are replayed after transient
	// transport drops or upstream 5xx errors. Defaults to false.
	AllowMutatingRetries bool

	// RateLimit sets the fallback limit used when no provider-specific entry matches.
	// A non-positive or NaN RequestsPerSecond disables this limiter; Burst values
	// less than or equal to zero default to one.
	RateLimit *RateLimitConfig

	// ProviderRateLimits configures independent limits by provider name, URL host,
	// or URL hostname. Selection checks WithRateLimitProvider first, then req.URL.Host,
	// then req.URL.Hostname(), and finally RateLimit. A matching entry with a
	// non-positive or NaN RequestsPerSecond disables limiting for that provider.
	ProviderRateLimits map[string]RateLimitConfig

	// TracerProvider is an optional OpenTelemetry TracerProvider for outbound HTTP spans.
	// When nil, the global OpenTelemetry TracerProvider is used.
	TracerProvider trace.TracerProvider

	// MeterProvider is an optional OpenTelemetry MeterProvider for outbound HTTP metrics.
	// When nil, the global OpenTelemetry MeterProvider is used.
	MeterProvider metric.MeterProvider

	// TextMapPropagator is an optional OpenTelemetry TextMapPropagator for trace context injection.
	// When nil, the global OpenTelemetry TextMapPropagator is used.
	TextMapPropagator propagation.TextMapPropagator
}

// HTTPClient executes HTTP requests for payment provider clients with production-ready defaults,
// automated exponential backoff retries, and centralized idempotency policy enforcement.
type HTTPClient struct {
	// Provider implementations hold *HTTPClient as a pointer field rather than embedding
	// to avoid method promotion, prevent mutex copying, and share connection pools across services.
	client               *http.Client
	logger               *slog.Logger
	dumpWriter           io.Writer
	scrubber             Scrubber
	dumpMu               sync.Mutex
	maxAttempts          int
	retryBaseDelay       time.Duration
	idempotencyPolicy    IdempotencyPolicy
	allowMutatingRetries bool
	rateLimiter          *providerRateLimiter
	retryPolicy          RetryPolicy
	tracer               trace.Tracer
	httpCalls            metric.Int64Counter
	httpLatency          metric.Float64Histogram
	propagator           propagation.TextMapPropagator
}

// NewHTTPClient creates a configured HTTP client suitable for payment gateway transport operations.
func NewHTTPClient(config HTTPClientConfig) *HTTPClient {
	connectionTimeout := config.ConnectionTimeout
	if connectionTimeout <= 0 {
		connectionTimeout = defaultConnectionTimeout
	}

	requestTimeout := config.RequestTimeout
	if requestTimeout <= 0 {
		requestTimeout = defaultRequestTimeout
	}

	retryBaseDelay := config.RetryBaseDelay
	if retryBaseDelay <= 0 {
		retryBaseDelay = defaultRetryBaseDelay
	}

	maxAttempts := config.MaxAttempts
	if maxAttempts <= 0 || maxAttempts > defaultMaxAttempts {
		maxAttempts = defaultMaxAttempts
	}
	policy := RetryPolicy{
		InitialDelay: retryBaseDelay,
		MinDelay:     min(defaultRetryMinDelay, retryBaseDelay),
		MaxDelay:     defaultRetryMaxDelay,
		MaxAttempts:  maxAttempts,
	}
	if config.RetryPolicy != nil {
		policy = *config.RetryPolicy
		if policy.InitialDelay <= 0 {
			policy.InitialDelay = retryBaseDelay
		}
		if policy.MinDelay < 0 {
			policy.MinDelay = 0
		}
		if policy.MaxDelay <= 0 {
			policy.MaxDelay = defaultRetryMaxDelay
		}
		if policy.MinDelay > policy.MaxDelay {
			policy.MinDelay = policy.MaxDelay
		}
		if policy.MaxAttempts <= 0 {
			policy.MaxAttempts = maxAttempts
		}
		policy.RetryableStatusCodes = append([]int(nil), policy.RetryableStatusCodes...)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{
		Timeout: connectionTimeout,
	}).DialContext

	if config.TLSConfig != nil {
		transport.TLSClientConfig = config.TLSConfig.Clone()
	}

	scrubber := config.Scrubber
	if scrubber == nil {
		scrubber = NewDefaultScrubber()
	}

	var logger *slog.Logger
	if config.Logger != nil {
		logger = slog.New(NewScrubbingHandler(config.Logger.Handler(), scrubber))
	}

	var tracer trace.Tracer
	if config.TracerProvider != nil {
		tracer = config.TracerProvider.Tracer(instrumentationName)
	}

	var calls metric.Int64Counter
	var latency metric.Float64Histogram
	if config.MeterProvider != nil {
		m := config.MeterProvider.Meter(instrumentationName)
		calls, _ = m.Int64Counter("paykit.http.client.requests", metric.WithDescription("Number of outbound HTTP attempts"))
		latency, _ = m.Float64Histogram("paykit.http.client.duration", metric.WithUnit("s"), metric.WithDescription("Duration of outbound HTTP attempts"))
	}

	return &HTTPClient{
		client: &http.Client{
			Timeout:   requestTimeout,
			Transport: transport,
		},
		logger:               logger,
		dumpWriter:           config.DumpWriter,
		scrubber:             scrubber,
		maxAttempts:          policy.MaxAttempts,
		retryBaseDelay:       retryBaseDelay,
		idempotencyPolicy:    config.IdempotencyPolicy,
		allowMutatingRetries: config.AllowMutatingRetries,
		rateLimiter:          newProviderRateLimiter(config.RateLimit, config.ProviderRateLimits),
		retryPolicy:          policy,
		tracer:               tracer,
		httpCalls:            calls,
		httpLatency:          latency,
		propagator:           config.TextMapPropagator,
	}
}

// SetTransport replaces the underlying HTTP transport. This is primarily intended for
// testing environments where a test server's custom transport must be injected.
func (c *HTTPClient) SetTransport(rt http.RoundTripper) {
	c.client.Transport = rt
}

// Do sends req with ctx and returns the final HTTP response.
// It centralizes Idempotency-Key validation, auto-generation, exponential backoff retries with jitter,
// and audit logging.
//
// Side Effects & Caller Responsibilities:
//   - req.Body is consumed and closed upon request transmission.
//   - If req has a body and is eligible for retry (idempotent methods or requests
//     carrying an Idempotency-Key header), req.GetBody must be non-nil so the
//     payload can be replayed; otherwise Do returns an error before dispatch.
//     Callers constructing requests with standard constructors like http.NewRequestWithContext
//     using bytes.Reader, bytes.Buffer, or strings.Reader will have req.GetBody automatically populated.
//   - The caller is responsible for closing the returned resp.Body when err is nil.
func (c *HTTPClient) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, fmt.Errorf("paykit: nil http request")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return c.execute(ctx, req)
}

// DoRequest sends req using req.Context() as the execution context.
func (c *HTTPClient) DoRequest(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, fmt.Errorf("paykit: nil http request")
	}
	ctx := req.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return c.Do(ctx, req)
}

func (c *HTTPClient) execute(ctx context.Context, req *http.Request) (*http.Response, error) {
	if c == nil {
		c = NewHTTPClient(HTTPClientConfig{})
	}
	client := c.client
	if client == nil {
		client = NewHTTPClient(HTTPClientConfig{}).client
	}

	var idempotencyKey string
	if isMutatingMethod(req.Method) {
		idempotencyKey = req.Header.Get(headerIdempotencyKey)
		if idempotencyKey == "" {
			switch c.idempotencyPolicy {
			case IdempotencyPolicyRequire:
				return nil, ErrMissingIdempotencyKeySentinel
			case IdempotencyPolicyAutoGenerate:
				key, err := generateIdempotencyKey()
				if err != nil {
					return nil, fmt.Errorf("paykit: failed to generate idempotency key: %w", err)
				}
				idempotencyKey = key
			case IdempotencyPolicyOptional:
				// Proceed without key; request will not be eligible for retries
			}
		}
	}

	policy := c.retryPolicy
	attempts := policy.MaxAttempts
	if attempts <= 0 {
		attempts = defaultMaxAttempts
	}

	if policy.InitialDelay <= 0 {
		policy.InitialDelay = c.retryBaseDelay
	}
	if policy.MinDelay < 0 {
		policy.MinDelay = 0
	}
	if policy.MaxDelay <= 0 {
		policy.MaxDelay = defaultRetryMaxDelay
	}
	if policy.MinDelay > policy.MaxDelay {
		policy.MinDelay = policy.MaxDelay
	}

	canRetry := c.isRetryableMethod(req.Method, idempotencyKey)
	hasBody := req.Body != nil && req.Body != http.NoBody

	// When retries are possible and a body is present, GetBody must be non-nil
	if canRetry && attempts > 1 && hasBody && req.GetBody == nil {
		return nil, errors.New("paykit: request body cannot be replayed; set req.GetBody or use a single-attempt client")
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		var attemptReq *http.Request
		if attempt == 1 {
			attemptReq = req.Clone(ctx)
		} else {
			var err error
			attemptReq, err = cloneRequestForRetry(ctx, req)
			if err != nil {
				return nil, err
			}
		}

		if idempotencyKey != "" {
			if attemptReq.Header == nil {
				attemptReq.Header = make(http.Header)
			}
			attemptReq.Header.Set(headerIdempotencyKey, idempotencyKey)
		}
		if err := c.waitForRateLimit(ctx, attemptReq); err != nil {
			if lastErr != nil {
				return nil, fmt.Errorf("%w: previous request error: %v", err, lastErr)
			}
			return nil, err
		}

		attrs := []attribute.KeyValue{
			attribute.String("payment.provider", attemptReq.URL.Hostname()),
			attribute.String("http.method", attemptReq.Method),
			attribute.Int("http.attempt", attempt),
		}
		tracer := c.tracer
		if tracer == nil {
			tracer = otel.GetTracerProvider().Tracer(instrumentationName)
		}
		propagator := c.propagator
		if propagator == nil {
			propagator = otel.GetTextMapPropagator()
		}
		calls := c.httpCalls
		latencyHist := c.httpLatency
		if calls == nil || latencyHist == nil {
			m := otel.GetMeterProvider().Meter(instrumentationName)
			if calls == nil {
				calls, _ = m.Int64Counter("paykit.http.client.requests", metric.WithDescription("Number of outbound HTTP attempts"))
			}
			if latencyHist == nil {
				latencyHist, _ = m.Float64Histogram("paykit.http.client.duration", metric.WithUnit("s"), metric.WithDescription("Duration of outbound HTTP attempts"))
			}
		}

		attemptCtx, span := tracer.Start(ctx, "http.client.request", trace.WithSpanKind(trace.SpanKindClient))
		span.SetAttributes(attrs...)
		attemptReq = attemptReq.WithContext(attemptCtx)
		if attemptReq.Header == nil {
			attemptReq.Header = make(http.Header)
		}
		propagator.Inject(attemptCtx, propagation.HeaderCarrier(attemptReq.Header))
		started := time.Now()
		c.dumpRequest(attemptReq)
		c.logDebug("sending http request",
			"method", attemptReq.Method,
			"url", attemptReq.URL.String(),
			"attempt", attempt,
		)

		resp, err := client.Do(attemptReq)
		latency := time.Since(started).Seconds()
		statusCode := 0
		if resp != nil {
			statusCode = resp.StatusCode
		}
		resultAttrs := append([]attribute.KeyValue(nil), attrs...)
		if statusCode != 0 {
			resultAttrs = append(resultAttrs, attribute.Int("http.status_code", statusCode))
		}
		calls.Add(attemptCtx, 1, metric.WithAttributes(resultAttrs...))
		latencyHist.Record(attemptCtx, latency, metric.WithAttributes(resultAttrs...))
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		if statusCode != 0 {
			span.SetAttributes(attribute.Int("http.status_code", statusCode))
			if statusCode >= http.StatusBadRequest {
				span.SetStatus(codes.Error, http.StatusText(statusCode))
			}
		}
		span.End()
		if err == nil {
			c.dumpResponse(resp)
			c.logDebug("received http response",
				"method", attemptReq.Method,
				"url", attemptReq.URL.String(),
				"attempt", attempt,
				"status", resp.StatusCode,
			)

			// 429 Too Many Requests: honor Retry-After header or fall back to jittered backoff
			if resp.StatusCode == http.StatusTooManyRequests && c.canRetry(attemptReq, resp, nil) {
				if attempt == attempts {
					return resp, nil
				}

				retryAfterHeader := resp.Header.Get("Retry-After")
				delay, ok := parseRetryAfter(retryAfterHeader)
				if !ok {
					delay = calculateRetryDelay(policy, attempt)
				} else {
					if delay > policy.MaxDelay {
						delay = policy.MaxDelay
					}
					if delay < policy.MinDelay {
						delay = policy.MinDelay
					}
				}

				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()

				if err := sleepFor(ctx, delay); err != nil {
					return nil, err
				}
				continue
			}

			if !c.canRetry(attemptReq, resp, nil) || attempt == attempts {
				return resp, nil
			}

			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		} else {
			lastErr = err
			c.logDebug("http request failed",
				"method", attemptReq.Method,
				"url", attemptReq.URL.String(),
				"attempt", attempt,
				"error", err,
			)

			if !c.canRetry(attemptReq, nil, err) || attempt == attempts {
				return nil, err
			}
		}

		if err := sleepFor(ctx, calculateRetryDelay(policy, attempt)); err != nil {
			if lastErr != nil {
				return nil, fmt.Errorf("%w: previous request error: %v", err, lastErr)
			}
			return nil, err
		}
	}

	return nil, lastErr
}

func cloneRequestForRetry(ctx context.Context, req *http.Request) (*http.Request, error) {
	attemptReq := req.Clone(ctx)
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, fmt.Errorf("paykit: clone request body: %w", err)
		}
		attemptReq.Body = body
	}
	return attemptReq, nil
}

// isMutatingMethod reports whether the HTTP method alters server state.
func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// canRetry evaluates whether an HTTP request attempt warrants a retry.
// Safe idempotent methods (GET, HEAD, OPTIONS) are eligible for retries on transient errors and 5xx.
// Mutating methods (POST, PUT, PATCH, DELETE) are only retried when AllowMutatingRetries is explicitly
// enabled on the client AND an Idempotency-Key header is present.
func (c *HTTPClient) canRetry(req *http.Request, resp *http.Response, err error) bool {
	if req == nil {
		return false
	}
	if !c.isRetryableMethod(req.Method, req.Header.Get(headerIdempotencyKey)) {
		return false
	}
	if err != nil {
		return shouldRetryError(err)
	}
	if resp != nil {
		return isRetryableStatus(resp.StatusCode, c.retryPolicy.RetryableStatusCodes)
	}
	return false
}

func isRetryableStatus(status int, configured []int) bool {
	if len(configured) == 0 {
		return status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
	}
	for _, allowed := range configured {
		if status == allowed {
			return true
		}
	}
	return false
}

func calculateRetryDelay(policy RetryPolicy, attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	initial := policy.InitialDelay
	if initial <= 0 {
		initial = defaultRetryBaseDelay
	}
	minDelay := policy.MinDelay
	if minDelay < 0 {
		minDelay = 0
	}
	maxDelay := policy.MaxDelay
	if maxDelay <= 0 {
		maxDelay = defaultRetryMaxDelay
	}
	if minDelay > maxDelay {
		minDelay = maxDelay
	}
	backoff := initial
	for i := 1; i < attempt && backoff < maxDelay; i++ {
		if backoff > maxDelay/2 {
			backoff = maxDelay
			break
		}
		backoff *= 2
	}
	if backoff > maxDelay {
		backoff = maxDelay
	}
	variance := max(time.Duration(0), backoff-minDelay)
	if variance <= 0 {
		return minDelay
	}
	n, err := rand.Int(rand.Reader, new(big.Int).SetUint64(uint64(variance)+1))
	if err != nil {
		return minDelay + variance/2
	}
	return minDelay + time.Duration(n.Int64())
}

// canRetry evaluates whether req warrants a retry using default client safety settings (no mutating retries).
func canRetry(req *http.Request, resp *http.Response, err error) bool {
	var c *HTTPClient
	return c.canRetry(req, resp, err)
}

// isRetryableMethod reports whether the HTTP method may be safely retried.
// Safe idempotent methods (GET, HEAD, OPTIONS) are retryable.
// Mutating methods (POST, PUT, PATCH, DELETE) are only retried when AllowMutatingRetries
// is explicitly enabled on the client and an Idempotency-Key header is present.
func (c *HTTPClient) isRetryableMethod(method, idempotencyKey string) bool {
	if isMutatingMethod(method) {
		allow := false
		if c != nil {
			allow = c.allowMutatingRetries
		}
		return allow && idempotencyKey != ""
	}
	return true
}

func isRetryableMethod(req *http.Request) bool {
	if req == nil {
		return false
	}
	var c *HTTPClient
	return c.isRetryableMethod(req.Method, req.Header.Get(headerIdempotencyKey))
}

// shouldRetryError reports whether a transport error warrants a retry.
// Context cancellation, deadline expiry, TLS certificate errors, and permanent
// DNS failures are not retried because they will not resolve on the next attempt.
func shouldRetryError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		// TLS certificate errors are configuration problems, not transient failures.
		var certErr x509.CertificateInvalidError
		if errors.As(urlErr.Err, &certErr) {
			return false
		}
		// Permanent DNS failures (e.g. unknown host) will not change on retry.
		var dnsErr *net.DNSError
		if errors.As(urlErr.Err, &dnsErr) && !dnsErr.Temporary() {
			return false
		}
	}
	return true
}

// parseRetryAfter parses the value of a Retry-After response header.
// It supports both delay-seconds (e.g. "120") and HTTP-date formats.
// Returns false if the header is empty or cannot be parsed.
func parseRetryAfter(header string) (time.Duration, bool) {
	if header == "" {
		return 0, false
	}
	if secs, err := strconv.ParseFloat(header, 64); err == nil && secs >= 0 {
		return time.Duration(secs * float64(time.Second)), true
	}
	if t, err := http.ParseTime(header); err == nil {
		delay := time.Until(t)
		if delay < 0 {
			delay = 0
		}
		return delay, true
	}
	return 0, false
}

func calculateBackoffWithJitter(baseDelay time.Duration, attempt int) time.Duration {
	if baseDelay <= 0 {
		return 0
	}
	return calculateRetryDelay(RetryPolicy{
		InitialDelay: baseDelay,
		MinDelay:     baseDelay * 80 / 100,
		MaxDelay:     defaultRetryMaxDelay,
	}, attempt)
}

func sleepFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *HTTPClient) waitForRateLimit(ctx context.Context, req *http.Request) error {
	if c == nil || c.rateLimiter == nil {
		return nil
	}
	return c.rateLimiter.wait(ctx, req)
}

func (c *HTTPClient) logDebug(message string, args ...any) {
	if c.logger != nil {
		c.logger.Debug(message, args...)
	}
}

func (c *HTTPClient) dumpRequest(req *http.Request) {
	if c.dumpWriter == nil {
		return
	}
	c.dumpMu.Lock()
	defer c.dumpMu.Unlock()

	dump, err := httputil.DumpRequestOut(req, true)
	if err != nil {
		c.logDebug("failed to dump http request", "error", err)
		return
	}
	scrubber := c.scrubber
	if scrubber == nil {
		scrubber = NewDefaultScrubber()
	}
	dump = []byte(scrubber.Scrub(string(dump)))
	_, _ = c.dumpWriter.Write(dump)
	_, _ = c.dumpWriter.Write([]byte("\n"))
}

func (c *HTTPClient) dumpResponse(resp *http.Response) {
	if c.dumpWriter == nil {
		return
	}
	c.dumpMu.Lock()
	defer c.dumpMu.Unlock()

	dump, err := httputil.DumpResponse(resp, true)
	if err != nil {
		c.logDebug("failed to dump http response", "error", err)
		return
	}
	scrubber := c.scrubber
	if scrubber == nil {
		scrubber = NewDefaultScrubber()
	}
	dump = []byte(scrubber.Scrub(string(dump)))
	_, _ = c.dumpWriter.Write(dump)
	_, _ = c.dumpWriter.Write([]byte("\n"))
}

// generateIdempotencyKey generates an RFC 4122 compliant UUIDv4 using crypto/rand.
func generateIdempotencyKey() (string, error) {
	var u [16]byte
	if _, err := io.ReadFull(rand.Reader, u[:]); err != nil {
		return "", err
	}
	u[6] = (u[6] & 0x0f) | 0x40 // Version 4
	u[8] = (u[8] & 0x3f) | 0x80 // Variant RFC 4122
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16]), nil
}
