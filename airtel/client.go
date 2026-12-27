package airtel

import (
	"context"
	"errors"
	"strings"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

const (
	// SandboxBaseURL is the base URL for the Airtel Money UAT/sandbox environment.
	SandboxBaseURL = "https://openapiuat.airtel.africa"

	// ProductionBaseURL is the base URL for the Airtel Money live production environment.
	ProductionBaseURL = "https://openapi.airtel.africa"

	defaultCountry  = "KE"
	defaultCurrency = "KES"
)

// AccessTokenProvider supplies OAuth2 access tokens for Airtel Money API requests.
type AccessTokenProvider interface {
	GetAccessToken(ctx context.Context) (string, error)
}

// Environment specifies the target deployment environment for Airtel Money endpoints.
type Environment string

const (
	// EnvironmentSandbox targets the Airtel Money UAT/sandbox environment.
	EnvironmentSandbox Environment = "sandbox"

	// EnvironmentProduction targets the Airtel Money live production environment.
	EnvironmentProduction Environment = "production"
)

// Config encapsulates credentials and default settings for initializing an Airtel Money Gateway.
type Config struct {
	// ClientID is the Airtel Money Open API OAuth2 client ID.
	ClientID string

	// ClientSecret is the Airtel Money Open API OAuth2 client secret.
	ClientSecret string

	// Country is the ISO 3166-1 alpha-2 country code sent in the X-Country header (defaults to "KE").
	Country string

	// Currency is the ISO 4217 currency code sent in the X-Currency header (defaults to "KES").
	Currency string

	// DisbursementPIN is the Airtel disbursement PIN used for B2C payouts.
	// Per the Airtel Disbursement API, the PIN must be an encrypted 4-digit
	// PIN. Callers must provide an encrypted PIN for now; built-in RSA PIN
	// encryption can be added in a follow-up. It can be overridden per
	// request via DisbursementRequest.Metadata["pin"].
	DisbursementPIN string

	// Environment specifies whether to use sandbox or live endpoints (defaults to EnvironmentSandbox).
	Environment Environment

	// BaseURL optionally overrides the endpoint URL (useful for mocking and integration tests).
	BaseURL string

	// HTTPClient is the underlying HTTP transport client. If nil, a default paykit.HTTPClient is created.
	HTTPClient *paykit.HTTPClient
}

// Client sends HTTP requests to the Airtel Money Open API.
type Client struct {
	baseURL      string
	httpClient   *paykit.HTTPClient
	tokenManager AccessTokenProvider
	country      string
	currency     string
}

// NewClient creates an Airtel Money Open API transport client.
func NewClient(
	baseURL string,
	httpClient *paykit.HTTPClient,
	tokenManager AccessTokenProvider,
	country string,
	currency string,
) *Client {
	if httpClient == nil {
		httpClient = paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		})
	}
	if strings.TrimSpace(country) == "" {
		country = defaultCountry
	}
	if strings.TrimSpace(currency) == "" {
		currency = defaultCurrency
	}

	return &Client{
		baseURL:      baseURL,
		httpClient:   httpClient,
		tokenManager: tokenManager,
		country:      strings.ToUpper(strings.TrimSpace(country)),
		currency:     strings.ToUpper(strings.TrimSpace(currency)),
	}
}

// Gateway implements Airtel Money payment operations.
type Gateway struct {
	client *Client
	cfg    Config
}

// New initializes and returns a new Airtel Money Gateway configured with cfg.
//
// Required fields in cfg: ClientID and ClientSecret.
func New(cfg Config) (*Gateway, error) {
	if strings.TrimSpace(cfg.ClientID) == "" {
		return nil, errors.New("airtel: client ID is required")
	}
	if strings.TrimSpace(cfg.ClientSecret) == "" {
		return nil, errors.New("airtel: client secret is required")
	}

	if strings.TrimSpace(cfg.BaseURL) == "" {
		if cfg.Environment == EnvironmentProduction {
			cfg.BaseURL = ProductionBaseURL
		} else {
			cfg.BaseURL = SandboxBaseURL
		}
	}

	if strings.TrimSpace(cfg.Country) == "" {
		cfg.Country = defaultCountry
	} else {
		cfg.Country = strings.ToUpper(strings.TrimSpace(cfg.Country))
	}

	if strings.TrimSpace(cfg.Currency) == "" {
		cfg.Currency = defaultCurrency
	} else {
		cfg.Currency = strings.ToUpper(strings.TrimSpace(cfg.Currency))
	}

	if cfg.HTTPClient == nil {
		cfg.HTTPClient = paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		})
	}

	tokenManager := NewTokenManager(
		cfg.HTTPClient,
		cfg.ClientID,
		cfg.ClientSecret,
		cfg.BaseURL,
	)

	client := NewClient(
		cfg.BaseURL,
		cfg.HTTPClient,
		tokenManager,
		cfg.Country,
		cfg.Currency,
	)

	return &Gateway{
		client: client,
		cfg:    cfg,
	}, nil
}

// NewWithClient constructs a Gateway using an existing transport Client and Config.
func NewWithClient(client *Client, cfg Config) (*Gateway, error) {
	if client == nil {
		return nil, errors.New("airtel: client cannot be nil")
	}

	if strings.TrimSpace(cfg.Country) == "" {
		cfg.Country = client.country
	} else {
		cfg.Country = strings.ToUpper(strings.TrimSpace(cfg.Country))
	}

	if strings.TrimSpace(cfg.Currency) == "" {
		cfg.Currency = client.currency
	} else {
		cfg.Currency = strings.ToUpper(strings.TrimSpace(cfg.Currency))
	}

	return &Gateway{
		client: client,
		cfg:    cfg,
	}, nil
}

// Name returns the canonical provider identifier ("airtel").
func (g *Gateway) Name() string {
	return "airtel"
}
