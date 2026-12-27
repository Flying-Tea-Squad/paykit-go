package paykit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go/internal/telcoprefix"
)

var (
	// ErrNoGatewayConfigured is returned when an operation is invoked on a Client with no gateways registered.
	ErrNoGatewayConfigured = errors.New("paykit: no gateway configured")

	// ErrAmbiguousGateway is returned when multiple gateways are registered on a Client
	// without a default gateway and a request does not specify a provider or match a phone prefix.
	ErrAmbiguousGateway = errors.New("paykit: ambiguous gateway route; specify metadata[\"provider\"] or configure WithDefaultGateway")

	// ErrDisbursementNotSupported is returned when Disburse is routed to a gateway that does not implement Disburser.
	ErrDisbursementNotSupported = errors.New("paykit: gateway does not support disbursement")

	// ErrNilRequest is returned when a nil request pointer is passed to Client methods.
	ErrNilRequest = errors.New("paykit: request cannot be nil")
)

// Option configures a Client during construction via New.
type Option func(*Client)

// WithGateway registers a Gateway with the Client under its canonical lowercase Name().
// Nil gateways or gateways with empty names are ignored.
func WithGateway(gw Gateway) Option {
	return func(c *Client) {
		if gw == nil {
			return
		}
		name := strings.ToLower(strings.TrimSpace(gw.Name()))
		if name == "" {
			return
		}
		c.gateways[name] = gw
	}
}

// WithDefaultGateway sets the fallback gateway name used when no provider is specified
// and phone-based routing does not select a gateway.
func WithDefaultGateway(name string) Option {
	return func(c *Client) {
		c.defaultGateway = strings.ToLower(strings.TrimSpace(name))
	}
}

// WithHTTPClient stores a shared HTTPClient on the Client for retrieval via HTTPClient().
// It does not retroactively reconfigure gateways that were already constructed and passed to
// WithGateway; callers who want gateways to share this transport should pass the HTTPClient
// when constructing each gateway.
func WithHTTPClient(hc *HTTPClient) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithTimeout configures a default per-operation timeout applied to requests when
// the caller's context does not already have an earlier deadline.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// Client is a high-level facade that manages multiple payment gateways, optional
// per-operation timeouts, and automatic phone-based provider routing.
//
// Concurrency: Client is safe for concurrent use by multiple goroutines.
type Client struct {
	mu             sync.RWMutex
	gateways       map[string]Gateway
	defaultGateway string
	httpClient     *HTTPClient
	timeout        time.Duration
}

// New creates a configured Client facade.
// If WithDefaultGateway is specified, New verifies that the named gateway was also
// registered via WithGateway, returning an error wrapping ErrUnknownGateway otherwise.
func New(opts ...Option) (*Client, error) {
	c := &Client{
		gateways: make(map[string]Gateway),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	if c.httpClient == nil {
		c.httpClient = NewHTTPClient(HTTPClientConfig{})
	}
	if c.defaultGateway != "" {
		if _, ok := c.gateways[c.defaultGateway]; !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownGateway, c.defaultGateway)
		}
	}
	return c, nil
}

// Gateway returns the registered Gateway with the given name (case-insensitive).
// If no matching gateway is registered, it returns an error wrapping ErrUnknownGateway.
func (c *Client) Gateway(name string) (Gateway, error) {
	if c == nil {
		return nil, ErrNoGatewayConfigured
	}
	normalized := strings.ToLower(strings.TrimSpace(name))
	c.mu.RLock()
	defer c.mu.RUnlock()
	gw, ok := c.gateways[normalized]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownGateway, name)
	}
	return gw, nil
}

// HTTPClient returns the shared HTTPClient stored via WithHTTPClient, or a default
// HTTPClient if none was provided.
func (c *Client) HTTPClient() *HTTPClient {
	if c == nil {
		return nil
	}
	return c.httpClient
}

// Timeout returns the default per-operation timeout configured on this Client.
func (c *Client) Timeout() time.Duration {
	if c == nil {
		return 0
	}
	return c.timeout
}

// Charge initiates a customer payment collection, routing to the provider specified in
// req.Metadata["provider"], or automatically detecting M-Pesa/Airtel from req.Phone,
// or falling back to the default (or sole) configured gateway.
//
// Because Kenya supports Mobile Number Portability (MNP), prefix-based phone routing reflects
// original Communication Authority of Kenya (CA) prefix allocations and cannot detect numbers
// ported to another operator. Pass req.Metadata["provider"] to route ported numbers explicitly.
func (c *Client) Charge(ctx context.Context, req *ChargeRequest) (*ChargeResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}
	gw, err := c.resolveGateway(req.Metadata, req.Phone)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := c.withOperationTimeout(ctx)
	defer cancel()
	return gw.Charge(callCtx, req)
}

// QueryStatus retrieves the current state of an initiated transaction, routing via
// req.Metadata["provider"] or falling back to the default (or sole) configured gateway.
func (c *Client) QueryStatus(ctx context.Context, req *StatusRequest) (*StatusResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}
	gw, err := c.resolveGateway(req.Metadata, "")
	if err != nil {
		return nil, err
	}
	callCtx, cancel := c.withOperationTimeout(ctx)
	defer cancel()
	return gw.QueryStatus(callCtx, req)
}

// Refund initiates a full or partial reversal, routing via req.Metadata["provider"]
// or falling back to the default (or sole) configured gateway.
func (c *Client) Refund(ctx context.Context, req *RefundRequest) (*RefundResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}
	gw, err := c.resolveGateway(req.Metadata, "")
	if err != nil {
		return nil, err
	}
	callCtx, cancel := c.withOperationTimeout(ctx)
	defer cancel()
	return gw.Refund(callCtx, req)
}

// Disburse transfers funds to a recipient via a gateway implementing Disburser,
// routing via req.Metadata["provider"], req.Phone prefix detection, or the default
// (or sole) configured gateway.
//
// Because Kenya supports Mobile Number Portability (MNP), prefix-based phone routing reflects
// original Communication Authority of Kenya (CA) prefix allocations and cannot detect numbers
// ported to another operator. Pass req.Metadata["provider"] to route ported numbers explicitly.
func (c *Client) Disburse(ctx context.Context, req *DisbursementRequest) (*DisbursementResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}
	gw, err := c.resolveGateway(req.Metadata, req.Phone)
	if err != nil {
		return nil, err
	}
	disburser, ok := gw.(Disburser)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDisbursementNotSupported, gw.Name())
	}
	callCtx, cancel := c.withOperationTimeout(ctx)
	defer cancel()
	return disburser.Disburse(callCtx, req)
}

func (c *Client) withOperationTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if c.timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.timeout)
}

func (c *Client) resolveGateway(metadata map[string]string, phone string) (Gateway, error) {
	if c == nil {
		return nil, ErrNoGatewayConfigured
	}

	if metadata != nil {
		if explicit := strings.ToLower(strings.TrimSpace(metadata["provider"])); explicit != "" {
			return c.Gateway(explicit)
		}
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.gateways) == 0 {
		return nil, ErrNoGatewayConfigured
	}

	if phone != "" {
		if provider := detectProviderFromPhone(phone); provider != "" {
			if gw, ok := c.gateways[provider]; ok {
				return gw, nil
			}
		}
	}

	if c.defaultGateway != "" {
		if gw, ok := c.gateways[c.defaultGateway]; ok {
			return gw, nil
		}
		return nil, fmt.Errorf("%w: %q", ErrUnknownGateway, c.defaultGateway)
	}

	if len(c.gateways) == 1 {
		for _, gw := range c.gateways {
			return gw, nil
		}
	}

	return nil, ErrAmbiguousGateway
}

func detectProviderFromPhone(phone string) string {
	normalized, err := FormatKenyanPhone(phone)
	if err != nil || len(normalized) < 6 {
		return ""
	}
	operator, ok := telcoprefix.Lookup(normalized[3:6])
	if !ok {
		return ""
	}
	switch operator {
	case telcoprefix.OperatorSafaricom:
		return "mpesa"
	case telcoprefix.OperatorAirtel:
		return "airtel"
	default:
		return ""
	}
}
