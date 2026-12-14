package mpesa

import (
	"os"
	"strings"

	"github.com/Flying-Tea-Squad/paykit-go"
)

func init() {
	paykit.Register("mpesa", func() (paykit.Gateway, error) {
		return NewFromEnv()
	})
}

// ConfigFromEnv constructs an M-Pesa Config from standard MPESA_* environment variables.
//
// Supported variables:
//   - MPESA_CONSUMER_KEY
//   - MPESA_CONSUMER_SECRET
//   - MPESA_PASSKEY
//   - MPESA_BUSINESS_SHORT_CODE (falls back to MPESA_SHORT_CODE)
//   - MPESA_ENVIRONMENT ("sandbox" or "production")
//   - MPESA_BASE_URL
//   - MPESA_CALLBACK_URL
//   - MPESA_INITIATOR_NAME
//   - MPESA_SECURITY_CREDENTIAL
//   - MPESA_RESULT_URL
//   - MPESA_QUEUE_TIMEOUT_URL
func ConfigFromEnv() Config {
	shortCode := strings.TrimSpace(os.Getenv("MPESA_BUSINESS_SHORT_CODE"))
	if shortCode == "" {
		shortCode = strings.TrimSpace(os.Getenv("MPESA_SHORT_CODE"))
	}

	env := Environment(strings.ToLower(strings.TrimSpace(os.Getenv("MPESA_ENVIRONMENT"))))

	return Config{
		ConsumerKey:        strings.TrimSpace(os.Getenv("MPESA_CONSUMER_KEY")),
		ConsumerSecret:     strings.TrimSpace(os.Getenv("MPESA_CONSUMER_SECRET")),
		Passkey:            strings.TrimSpace(os.Getenv("MPESA_PASSKEY")),
		BusinessShortCode:  shortCode,
		Environment:        env,
		BaseURL:            strings.TrimSpace(os.Getenv("MPESA_BASE_URL")),
		CallbackURL:        strings.TrimSpace(os.Getenv("MPESA_CALLBACK_URL")),
		InitiatorName:      strings.TrimSpace(os.Getenv("MPESA_INITIATOR_NAME")),
		SecurityCredential: strings.TrimSpace(os.Getenv("MPESA_SECURITY_CREDENTIAL")),
		ResultURL:          strings.TrimSpace(os.Getenv("MPESA_RESULT_URL")),
		QueueTimeOutURL:    strings.TrimSpace(os.Getenv("MPESA_QUEUE_TIMEOUT_URL")),
	}
}

// NewFromEnv initializes and returns a new M-Pesa Gateway configured from MPESA_* environment variables.
func NewFromEnv() (*Gateway, error) {
	return New(ConfigFromEnv())
}
