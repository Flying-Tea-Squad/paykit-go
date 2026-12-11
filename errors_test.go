package paykit_test

import (
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

func TestMapGatewayErrorCode(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		code     string
		expected string
	}{
		{
			name:     "Provider-specific lookup for insufficient funds",
			provider: "mpesa",
			code:     "1",
			expected: paykit.ErrInsufficientFunds,
		},
		{
			name:     "Provider-specific lookup for transaction expired timeout",
			provider: "mpesa",
			code:     "1019",
			expected: paykit.ErrTimeout,
		},
		{
			name:     "Provider-specific lookup for user cancellation",
			provider: "mpesa",
			code:     "1032",
			expected: paykit.ErrUserCancelled,
		},
		{
			name:     "Provider-specific lookup for PIN timeout",
			provider: "mpesa",
			code:     "1037",
			expected: paykit.ErrPinTimeout,
		},
		{
			name:     "Provider-specific lookup for invalid phone number",
			provider: "mpesa",
			code:     "2001",
			expected: paykit.ErrInvalidPhoneNumber,
		},
		{
			name:     "Provider-specific lookup for daily limit exceeded",
			provider: "mpesa",
			code:     "SFC_IC_0000006",
			expected: paykit.ErrDailyLimitExceeded,
		},
		{
			name:     "Provider-specific lookup for invalid shortcode",
			provider: "mpesa",
			code:     "SFC_IC_0000003",
			expected: paykit.ErrInvalidShortCode,
		},
		{
			name:     "Casing and whitespace resilience in provider name",
			provider: " Mpesa ",
			code:     "1032",
			expected: paykit.ErrUserCancelled,
		},
		{
			name:     "Uppercase provider name",
			provider: "MPESA",
			code:     "1025",
			expected: paykit.ErrTimeout,
		},
		{
			name:     "Fallback to default generic code",
			provider: "bogus",
			code:     "INVALID_PHONE",
			expected: paykit.ErrInvalidPhoneNumber,
		},
		{
			name:     "Fallback to default generic code for unknown provider",
			provider: "airtel",
			code:     "INSUFFICIENT_FUNDS",
			expected: paykit.ErrInsufficientFunds,
		},
		{
			name:     "Empty provider falls back to default",
			provider: "",
			code:     "TIMEOUT",
			expected: paykit.ErrTimeout,
		},
		{
			name:     "Unknown error code for known provider returns ErrProcessingError",
			provider: "mpesa",
			code:     "UNKNOWN_999",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Unknown error code for unknown provider returns ErrProcessingError",
			provider: "unknown_gateway",
			code:     "RANDOM_ERR",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Airtel collection incorrect pin maps to pin timeout",
			provider: "airtel",
			code:     "DP00800001002",
			expected: paykit.ErrPinTimeout,
		},
		{
			name:     "Airtel collection withdrawal limit maps to daily limit exceeded",
			provider: "airtel",
			code:     "DP00800001003",
			expected: paykit.ErrDailyLimitExceeded,
		},
		{
			name:     "Airtel collection insufficient balance maps to insufficient funds",
			provider: "airtel",
			code:     "DP00800001007",
			expected: paykit.ErrInsufficientFunds,
		},
		{
			name:     "Airtel collection timed out maps to request timeout",
			provider: "airtel",
			code:     "DP00800001024",
			expected: paykit.ErrTimeout,
		},
		{
			name:     "Airtel disbursement limit maps to daily limit exceeded",
			provider: "airtel",
			code:     "DP00900001003",
			expected: paykit.ErrDailyLimitExceeded,
		},
		{
			name:     "Airtel disbursement insufficient funds maps to insufficient funds",
			provider: "airtel",
			code:     "DP00900001007",
			expected: paykit.ErrInsufficientFunds,
		},
		{
			name:     "Airtel disbursement invalid mobile maps to invalid phone number",
			provider: "airtel",
			code:     "DP00900001012",
			expected: paykit.ErrInvalidPhoneNumber,
		},
		{
			name:     "Airtel disbursement timed out maps to request timeout",
			provider: "airtel",
			code:     "DP00900001014",
			expected: paykit.ErrTimeout,
		},
		{
			name:     "Airtel disbursement duplicate transaction maps to duplicate",
			provider: "airtel",
			code:     "DP00900001017",
			expected: paykit.ErrDuplicate,
		},
		{
			name:     "Airtel ESB invalid MSISDN length maps to invalid phone number",
			provider: "airtel",
			code:     "ESB000033",
			expected: paykit.ErrInvalidPhoneNumber,
		},
		{
			name:     "Airtel ESB invalid MSISDN not starting with 0 maps to invalid phone number",
			provider: "airtel",
			code:     "ESB000036",
			expected: paykit.ErrInvalidPhoneNumber,
		},
		{
			name:     "Airtel ESB external transaction id exists maps to duplicate",
			provider: "airtel",
			code:     "ESB000041",
			expected: paykit.ErrDuplicate,
		},
		{
			name:     "Airtel ROUTER007 maps to auth failed",
			provider: "airtel",
			code:     "ROUTER007",
			expected: paykit.ErrAuthFailed,
		},
		{
			name:     "Airtel ROUTER115 maps to pin timeout",
			provider: "airtel",
			code:     "ROUTER115",
			expected: paykit.ErrPinTimeout,
		},
		{
			name:     "Airtel ROUTER117 maps to request timeout",
			provider: "airtel",
			code:     "ROUTER117",
			expected: paykit.ErrTimeout,
		},
		{
			name:     "Airtel provider name case/whitespace resilience",
			provider: " Airtel ",
			code:     "DP00800001003",
			expected: paykit.ErrDailyLimitExceeded,
		},
		{
			name:     "Airtel error code lowercase resilience",
			provider: "airtel",
			code:     "dp00800001003",
			expected: paykit.ErrDailyLimitExceeded,
		},
		{
			name:     "Airtel DP00800001001 success code is not an error mapping",
			provider: "airtel",
			code:     "DP00800001001",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Airtel ESB invalid country name maps to processing error",
			provider: "airtel",
			code:     "ESB000034",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Airtel ESB invalid country name lowercase maps to processing error",
			provider: "airtel",
			code:     "esb000034",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Airtel collection ambiguous code maps to processing error",
			provider: "airtel",
			code:     "DP00800001000",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Airtel disbursement ambiguous code maps to processing error",
			provider: "airtel",
			code:     "DP00900001000",
			expected: paykit.ErrProcessingError,
		},
		{
			name:     "Airtel error code with whitespace is normalized",
			provider: " Airtel ",
			code:     " DP00800001007 ",
			expected: paykit.ErrInsufficientFunds,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := paykit.MapGatewayErrorCode(tc.provider, tc.code)
			if actual != tc.expected {
				t.Errorf("MapGatewayErrorCode(%q, %q) = %q, expected %q", tc.provider, tc.code, actual, tc.expected)
			}
		})
	}
}

func TestSentinelErrorsIntegrity(t *testing.T) {
	sentinels := []struct {
		sentinel error
		expected string
	}{
		{paykit.ErrUserCancelledSentinel, paykit.ErrUserCancelled},
		{paykit.ErrPinTimeoutSentinel, paykit.ErrPinTimeout},
		{paykit.ErrInvalidPhoneNumberSentinel, paykit.ErrInvalidPhoneNumber},
		{paykit.ErrDailyLimitExceededSentinel, paykit.ErrDailyLimitExceeded},
		{paykit.ErrInvalidShortCodeSentinel, paykit.ErrInvalidShortCode},
		{paykit.ErrProcessingErrorSentinel, paykit.ErrProcessingError},
		{paykit.ErrDuplicateSentinel, paykit.ErrDuplicate},
		{paykit.ErrAuthFailedSentinel, paykit.ErrAuthFailed},
		{paykit.ErrInsufficientFundsSentinel, paykit.ErrInsufficientFunds},
		{paykit.ErrTimeoutSentinel, paykit.ErrTimeout},
		{paykit.ErrMissingIdempotencyKeySentinel, paykit.ErrMissingIdempotencyKey},
		{paykit.ErrIncorrectNumberSentinel, paykit.ErrIncorrectNumber},
		{paykit.ErrInvalidNumberSentinel, paykit.ErrInvalidNumber},
		{paykit.ErrInvalidExpiryDateSentinel, paykit.ErrInvalidExpiryDate},
		{paykit.ErrInvalidCVCSentinel, paykit.ErrInvalidCVC},
		{paykit.ErrExpiredCardSentinel, paykit.ErrExpiredCard},
		{paykit.ErrCardDeclinedSentinel, paykit.ErrCardDeclined},
	}

	for _, s := range sentinels {
		if s.sentinel == nil {
			t.Errorf("Sentinel error for %q is nil", s.expected)
			continue
		}
		if s.sentinel.Error() != s.expected {
			t.Errorf("Sentinel error string = %q, expected %q", s.sentinel.Error(), s.expected)
		}
	}
}
