package telco

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/internal/telcoprefix"
)

// Telco identifies a Kenyan mobile network operator.
type Telco string

const (
	// TelcoSafaricom identifies Safaricom PLC (M-Pesa).
	TelcoSafaricom Telco = "safaricom"

	// TelcoAirtel identifies Airtel Networks Kenya (Airtel Money).
	TelcoAirtel Telco = "airtel"

	// TelcoUnknown identifies a valid Kenyan mobile number whose prefix is not
	// assigned to Safaricom or Airtel (for example, Telkom Kenya, Equitel, or Faiba).
	TelcoUnknown Telco = "unknown"
)

var (
	// ErrUnsupportedTelco is returned when a phone number belongs to an operator
	// without a supported or fallback gateway.
	ErrUnsupportedTelco = errors.New("telco: unsupported or unknown telco operator")

	// ErrGatewayNotConfigured is returned when no gateway is registered for the
	// detected telco and no fallback gateway is configured.
	ErrGatewayNotConfigured = errors.New("telco: no gateway configured for telco")

	// ErrNilRequest is returned when a nil request pointer is passed to the router.
	ErrNilRequest = errors.New("telco: request cannot be nil")
)

// DetectTelco parses a Kenyan phone number (local, formatted, or E.164) and
// returns the mobile network operator based on Communication Authority of Kenya
// (CA) prefix assignments.
//
// Invalid phone numbers return TelcoUnknown and an error wrapping
// [paykit.ErrInvalidPhoneNumberSentinel]. Valid Kenyan mobile numbers whose
// prefix is not allocated to Safaricom or Airtel return TelcoUnknown and a nil error.
//
// Because Kenya supports Mobile Number Portability (MNP), prefix-based
// detection reflects original CA prefix allocations and cannot detect numbers
// that have been ported to another operator.
func DetectTelco(phone string) (Telco, error) {
	normalized, err := paykit.FormatKenyanPhone(phone)
	if err != nil {
		return TelcoUnknown, err
	}

	// FormatKenyanPhone guarantees a 12-digit "254" + 9-digit national number.
	prefix := normalized[3:6]
	operator, ok := telcoprefix.Lookup(prefix)
	if !ok {
		return TelcoUnknown, nil
	}
	switch operator {
	case telcoprefix.OperatorSafaricom:
		return TelcoSafaricom, nil
	case telcoprefix.OperatorAirtel:
		return TelcoAirtel, nil
	default:
		return TelcoUnknown, nil
	}
}

// Option configures a [Router].
type Option func(*Router)

// WithGateway registers a [paykit.Gateway] for the specified telco operator.
func WithGateway(operator Telco, gw paykit.Gateway) Option {
	return func(r *Router) {
		if operator == "" || gw == nil {
			return
		}
		r.gateways[operator] = gw
	}
}

// WithSafaricom registers the [paykit.Gateway] used for Safaricom numbers (M-Pesa).
func WithSafaricom(gw paykit.Gateway) Option {
	return WithGateway(TelcoSafaricom, gw)
}

// WithAirtel registers the [paykit.Gateway] used for Airtel numbers (Airtel Money).
func WithAirtel(gw paykit.Gateway) Option {
	return WithGateway(TelcoAirtel, gw)
}

// WithFallback registers a default [paykit.Gateway] used when a number's telco
// is [TelcoUnknown] or has no operator-specific gateway configured.
func WithFallback(gw paykit.Gateway) Option {
	return func(r *Router) {
		r.fallback = gw
	}
}

// Router automatically selects a [paykit.Gateway] based on the customer's
// Kenyan MSISDN prefix. Router is safe for concurrent use by multiple goroutines.
type Router struct {
	mu       sync.RWMutex
	gateways map[Telco]paykit.Gateway
	fallback paykit.Gateway
}

// NewRouter constructs a [Router] configured with the provided options.
func NewRouter(opts ...Option) *Router {
	r := &Router{
		gateways: make(map[Telco]paykit.Gateway),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}
	return r
}

// Name returns the canonical identifier for the telco router.
func (r *Router) Name() string {
	return "telco-router"
}

// ResolveGateway detects the telco for phone and returns the configured
// [paykit.Gateway] along with the detected [Telco].
func (r *Router) ResolveGateway(phone string) (paykit.Gateway, Telco, error) {
	operator, err := DetectTelco(phone)
	if err != nil {
		return nil, TelcoUnknown, err
	}

	r.mu.RLock()
	gw := r.gateways[operator]
	fallback := r.fallback
	r.mu.RUnlock()

	if gw != nil {
		return gw, operator, nil
	}
	if fallback != nil {
		return fallback, operator, nil
	}
	if operator == TelcoUnknown {
		return nil, TelcoUnknown, ErrUnsupportedTelco
	}

	return nil, operator, fmt.Errorf("%w: %s", ErrGatewayNotConfigured, operator)
}

// Charge routes a payment collection request to the gateway matching req.Phone.
func (r *Router) Charge(ctx context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}

	gw, _, err := r.ResolveGateway(req.Phone)
	if err != nil {
		return nil, err
	}

	return gw.Charge(ctx, req)
}

// Disburse routes an outbound disbursement request to the gateway matching
// req.Phone, provided the selected gateway implements [paykit.Disburser].
func (r *Router) Disburse(ctx context.Context, req *paykit.DisbursementRequest) (*paykit.DisbursementResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}

	gw, _, err := r.ResolveGateway(req.Phone)
	if err != nil {
		return nil, err
	}

	disburser, ok := gw.(paykit.Disburser)
	if !ok {
		return nil, fmt.Errorf("telco: gateway %q does not support disbursements", gw.Name())
	}

	return disburser.Disburse(ctx, req)
}

// QueryStatus routes a status query using req.Metadata["telco"] (or the
// fallback gateway when configured), because [paykit.StatusRequest] does not
// include a phone number.
func (r *Router) QueryStatus(ctx context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}

	gw, err := r.resolveByMetadata(req.Metadata)
	if err != nil {
		return nil, err
	}

	return gw.QueryStatus(ctx, req)
}

// Refund routes a refund request using req.Metadata["telco"] (or the fallback
// gateway when configured), because [paykit.RefundRequest] does not include a
// phone number.
func (r *Router) Refund(ctx context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error) {
	if req == nil {
		return nil, ErrNilRequest
	}

	gw, err := r.resolveByMetadata(req.Metadata)
	if err != nil {
		return nil, err
	}

	return gw.Refund(ctx, req)
}

func (r *Router) resolveByMetadata(metadata map[string]string) (paykit.Gateway, error) {
	var operator Telco
	if metadata != nil {
		operator = Telco(strings.ToLower(strings.TrimSpace(metadata["telco"])))
	}

	r.mu.RLock()
	gw := r.gateways[operator]
	fallback := r.fallback
	r.mu.RUnlock()

	if gw != nil {
		return gw, nil
	}
	if fallback != nil {
		return fallback, nil
	}
	if operator == "" {
		return nil, fmt.Errorf("%w: missing metadata[\"telco\"]", ErrGatewayNotConfigured)
	}

	return nil, fmt.Errorf("%w: %s", ErrGatewayNotConfigured, operator)
}
