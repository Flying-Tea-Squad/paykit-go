package paykit

import (
	"errors"
	"strings"
)

// Standardized error codes returned by PayKit.
const (
	// Mobile money and payment rail error codes.
	ErrUserCancelled      = "user_cancelled"
	ErrPinTimeout         = "pin_timeout"
	ErrInvalidPhoneNumber = "invalid_phone_number"
	ErrDailyLimitExceeded = "daily_limit_exceeded"
	ErrInvalidShortCode   = "invalid_shortcode"

	// General payment processing error codes.
	ErrProcessingError       = "processing_error"
	ErrDuplicate             = "duplicate_transaction"
	ErrAuthFailed            = "authentication_failed"
	ErrInsufficientFunds     = "insufficient_funds"
	ErrTimeout               = "request_timeout"
	ErrMissingIdempotencyKey = "missing_idempotency_key"

	// Card gateway error codes.
	ErrIncorrectNumber   = "incorrect_number"
	ErrInvalidNumber     = "invalid_number"
	ErrInvalidExpiryDate = "invalid_expiry_date"
	ErrInvalidCVC        = "invalid_cvc"
	ErrExpiredCard       = "expired_card"
	ErrCardDeclined      = "card_declined"
)

// Sentinel errors for programmatic error checks.
var (
	// Mobile money sentinels.
	ErrUserCancelledSentinel      = errors.New(ErrUserCancelled)
	ErrPinTimeoutSentinel         = errors.New(ErrPinTimeout)
	ErrInvalidPhoneNumberSentinel = errors.New(ErrInvalidPhoneNumber)
	ErrDailyLimitExceededSentinel = errors.New(ErrDailyLimitExceeded)
	ErrInvalidShortCodeSentinel   = errors.New(ErrInvalidShortCode)

	// General payment processing sentinels.
	ErrProcessingErrorSentinel       = errors.New(ErrProcessingError)
	ErrDuplicateSentinel             = errors.New(ErrDuplicate)
	ErrAuthFailedSentinel            = errors.New(ErrAuthFailed)
	ErrInsufficientFundsSentinel     = errors.New(ErrInsufficientFunds)
	ErrTimeoutSentinel               = errors.New(ErrTimeout)
	ErrMissingIdempotencyKeySentinel = errors.New(ErrMissingIdempotencyKey)

	// Card gateway sentinels.
	ErrIncorrectNumberSentinel   = errors.New(ErrIncorrectNumber)
	ErrInvalidNumberSentinel     = errors.New(ErrInvalidNumber)
	ErrInvalidExpiryDateSentinel = errors.New(ErrInvalidExpiryDate)
	ErrInvalidCVCSentinel        = errors.New(ErrInvalidCVC)
	ErrExpiredCardSentinel       = errors.New(ErrExpiredCard)
	ErrCardDeclinedSentinel      = errors.New(ErrCardDeclined)
)

// gatewayErrorMap maps provider-specific error codes to standardized PayKit codes
// by provider namespace.
var gatewayErrorMap = map[string]map[string]string{
	"mpesa": {
		"1":              ErrInsufficientFunds,
		"1019":           ErrTimeout,
		"1025":           ErrTimeout,
		"1032":           ErrUserCancelled,
		"1037":           ErrPinTimeout,
		"2001":           ErrInvalidPhoneNumber,
		"SFC_IC_0000006": ErrDailyLimitExceeded,
		"SFC_IC_0000003": ErrInvalidShortCode,
	},
	"airtel": {
		// Envelope / generic API codes
		"400": ErrProcessingError,
		"401": ErrAuthFailed,
		"403": ErrAuthFailed,
		"404": ErrProcessingError,
		"408": ErrTimeout,
		"409": ErrDuplicate,
		"429": ErrDailyLimitExceeded,
		"500": ErrProcessingError,
		"503": ErrTimeout,
		// Airtel Money transaction / business codes (DP/ESB and common OpenAPI variants)
		"DP00800001000": ErrProcessingError,
		"DP00800001001": ErrInsufficientFunds,
		"DP00800001002": ErrProcessingError,
		"DP00800001003": ErrInvalidPhoneNumber,
		"DP00800001004": ErrInvalidPhoneNumber,
		"DP00800001005": ErrDailyLimitExceeded,
		"DP00800001006": ErrTimeout,
		"DP00800001007": ErrUserCancelled,
		"DP00800001008": ErrDuplicate,
		"DP00800001009": ErrAuthFailed,
		"DP00800001010": ErrPinTimeout,
		"DP00800001012": ErrInvalidShortCode,
		"DP00800001013": ErrProcessingError,
		"DP00800001024": ErrProcessingError,
		"DP00900001001": ErrProcessingError,
		"DP00900001003": ErrInvalidPhoneNumber,
		"DP00900001004": ErrInsufficientFunds,
		"DP00900001007": ErrUserCancelled,
		"DP00900001008": ErrTimeout,
		"DP00900001009": ErrDuplicate,
		"DP00900001010": ErrPinTimeout,
		"ESB000001":     ErrProcessingError,
		"ESB000004":     ErrAuthFailed,
		"ESB000008":     ErrInvalidPhoneNumber,
		"ESB000011":     ErrProcessingError,
		"ESB000014":     ErrDuplicate,
		"ESB000033":     ErrTimeout,
		"ESB000034":     ErrInsufficientFunds,
		"ESB000035":     ErrDailyLimitExceeded,
		"ESB000036":     ErrUserCancelled,
		"ESB000039":     ErrPinTimeout,
		"ESB000041":     ErrInvalidPhoneNumber,
		"ESB000045":     ErrProcessingError,
		// Status/semantic aliases that may appear as codes
		"INSUFFICIENT_FUNDS":    ErrInsufficientFunds,
		"INSUFFICIENT_BALANCE":  ErrInsufficientFunds,
		"INVALID_MSISDN":        ErrInvalidPhoneNumber,
		"INVALID_PHONE":         ErrInvalidPhoneNumber,
		"MSISDN_INVALID":        ErrInvalidPhoneNumber,
		"AUTH_FAILED":           ErrAuthFailed,
		"UNAUTHORIZED":          ErrAuthFailed,
		"FORBIDDEN":             ErrAuthFailed,
		"DUPLICATE":             ErrDuplicate,
		"DUPLICATE_TRANSACTION": ErrDuplicate,
		"ALREADY_PROCESSED":     ErrDuplicate,
		"TIMEOUT":               ErrTimeout,
		"EXPIRED":               ErrTimeout,
		"TRANSACTION_EXPIRED":   ErrTimeout,
		"USER_CANCELLED":        ErrUserCancelled,
		"CANCELLED":             ErrUserCancelled,
		"CANCELED":              ErrUserCancelled,
		"PIN_TIMEOUT":           ErrPinTimeout,
		"WRONG_PIN":             ErrPinTimeout,
		"INVALID_PIN":           ErrPinTimeout,
		"LIMIT_EXCEEDED":        ErrDailyLimitExceeded,
		"DAILY_LIMIT_EXCEEDED":  ErrDailyLimitExceeded,
		"INVALID_SHORTCODE":     ErrInvalidShortCode,
		// Airtel transaction status outcomes when surfaced as codes
		"TF":  ErrProcessingError,
		"TA":  ErrProcessingError,
		"TIP": ErrTimeout,
	},
	"pesapal": {},
	"default": {
		"INVALID_PHONE":      ErrInvalidPhoneNumber,
		"INSUFFICIENT_FUNDS": ErrInsufficientFunds,
		"AUTH_FAILED":        ErrAuthFailed,
		"DUPLICATE":          ErrDuplicate,
		"TIMEOUT":            ErrTimeout,
		"USER_CANCELLED":     ErrUserCancelled,
	},
}

// MapGatewayErrorCode translates a provider-specific error code into a
// standardized PayKit error code.
//
// The provider identifier is case-insensitive; it is automatically trimmed of
// whitespace and lowercased before lookup (e.g., "Mpesa" resolves to "mpesa").
//
// If the error code is not found within the provider's namespace, the generic
// "default" namespace is searched as a fallback. If the code remains unknown,
// ErrProcessingError is returned.
func MapGatewayErrorCode(provider, code string) string {
	normalizedProvider := strings.ToLower(strings.TrimSpace(provider))
	normalizedCode := strings.TrimSpace(code)
	upperCode := strings.ToUpper(normalizedCode)

	if providerMap, ok := gatewayErrorMap[normalizedProvider]; ok {
		if standardized, ok := providerMap[normalizedCode]; ok {
			return standardized
		}
		if upperCode != normalizedCode {
			if standardized, ok := providerMap[upperCode]; ok {
				return standardized
			}
		}
	}

	if defaultMap, ok := gatewayErrorMap["default"]; ok {
		if standardized, ok := defaultMap[normalizedCode]; ok {
			return standardized
		}
		if upperCode != normalizedCode {
			if standardized, ok := defaultMap[upperCode]; ok {
				return standardized
			}
		}
	}

	return ErrProcessingError
}
