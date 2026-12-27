package mpesa

import (
	"slices"
	"strings"
	"testing"

	"github.com/Flying-Tea-Squad/paykit-go"
)

func TestMpesaRegisteredInPaykit(t *testing.T) {
	gateways := paykit.RegisteredGateways()
	if !slices.Contains(gateways, "mpesa") {
		t.Fatalf("expected \"mpesa\" to be registered in %v", gateways)
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("MPESA_CONSUMER_KEY", "test-key")
	t.Setenv("MPESA_CONSUMER_SECRET", "test-secret")
	t.Setenv("MPESA_PASSKEY", "test-passkey")
	t.Setenv("MPESA_BUSINESS_SHORT_CODE", "174379")
	t.Setenv("MPESA_SHORT_CODE", "999999")
	t.Setenv("MPESA_ENVIRONMENT", "PRODUCTION")
	t.Setenv("MPESA_BASE_URL", "https://example.test")
	t.Setenv("MPESA_CALLBACK_URL", "https://example.test/callback")
	t.Setenv("MPESA_INITIATOR_NAME", "testapi")
	t.Setenv("MPESA_SECURITY_CREDENTIAL", "encrypted-cred")
	t.Setenv("MPESA_RESULT_URL", "https://example.test/result")
	t.Setenv("MPESA_QUEUE_TIMEOUT_URL", "https://example.test/timeout")

	cfg := ConfigFromEnv()
	if cfg.ConsumerKey != "test-key" {
		t.Errorf("ConsumerKey = %q, want %q", cfg.ConsumerKey, "test-key")
	}
	if cfg.ConsumerSecret != "test-secret" {
		t.Errorf("ConsumerSecret = %q, want %q", cfg.ConsumerSecret, "test-secret")
	}
	if cfg.Passkey != "test-passkey" {
		t.Errorf("Passkey = %q, want %q", cfg.Passkey, "test-passkey")
	}
	if cfg.BusinessShortCode != "174379" {
		t.Errorf("BusinessShortCode = %q, want %q", cfg.BusinessShortCode, "174379")
	}
	if cfg.Environment != EnvironmentProduction {
		t.Errorf("Environment = %q, want %q", cfg.Environment, EnvironmentProduction)
	}
	if cfg.BaseURL != "https://example.test" {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, "https://example.test")
	}
	if cfg.CallbackURL != "https://example.test/callback" {
		t.Errorf("CallbackURL = %q, want %q", cfg.CallbackURL, "https://example.test/callback")
	}
	if cfg.InitiatorName != "testapi" {
		t.Errorf("InitiatorName = %q, want %q", cfg.InitiatorName, "testapi")
	}
	if cfg.SecurityCredential != "encrypted-cred" {
		t.Errorf("SecurityCredential = %q, want %q", cfg.SecurityCredential, "encrypted-cred")
	}
	if cfg.ResultURL != "https://example.test/result" {
		t.Errorf("ResultURL = %q, want %q", cfg.ResultURL, "https://example.test/result")
	}
	if cfg.QueueTimeOutURL != "https://example.test/timeout" {
		t.Errorf("QueueTimeOutURL = %q, want %q", cfg.QueueTimeOutURL, "https://example.test/timeout")
	}
}

func TestConfigFromEnvShortCodeFallback(t *testing.T) {
	t.Setenv("MPESA_BUSINESS_SHORT_CODE", "")
	t.Setenv("MPESA_SHORT_CODE", "600999")

	cfg := ConfigFromEnv()
	if cfg.BusinessShortCode != "600999" {
		t.Errorf("BusinessShortCode = %q, want %q", cfg.BusinessShortCode, "600999")
	}
}

func TestNewFromEnvAndPaykitGet(t *testing.T) {
	t.Setenv("MPESA_CONSUMER_KEY", "test-key")
	t.Setenv("MPESA_CONSUMER_SECRET", "test-secret")
	t.Setenv("MPESA_PASSKEY", "test-passkey")
	t.Setenv("MPESA_BUSINESS_SHORT_CODE", "174379")
	t.Setenv("MPESA_ENVIRONMENT", "sandbox")

	gw, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv returned unexpected error: %v", err)
	}
	if gw == nil || gw.Name() != "mpesa" {
		t.Fatalf("unexpected gateway: %#v", gw)
	}

	resolved, err := paykit.Get("mpesa")
	if err != nil {
		t.Fatalf("paykit.Get(\"mpesa\") returned unexpected error: %v", err)
	}
	if resolved == nil || resolved.Name() != "mpesa" {
		t.Fatalf("unexpected resolved gateway: %#v", resolved)
	}
}

func TestNewFromEnvMissingRequiredVarsReturnsValidationError(t *testing.T) {
	t.Setenv("MPESA_CONSUMER_KEY", "")
	t.Setenv("MPESA_CONSUMER_SECRET", "")
	t.Setenv("MPESA_PASSKEY", "")
	t.Setenv("MPESA_BUSINESS_SHORT_CODE", "")
	t.Setenv("MPESA_SHORT_CODE", "")

	if _, err := NewFromEnv(); err == nil {
		t.Fatal("expected validation error from NewFromEnv when env vars are missing, got nil")
	}

	_, err := paykit.Get("mpesa")
	if err == nil || !strings.Contains(err.Error(), "consumer key") {
		t.Fatalf("expected descriptive validation error from paykit.Get(\"mpesa\"), got: %v", err)
	}
}
