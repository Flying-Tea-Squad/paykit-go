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
		// Collection codes (DP008...)
		"DP00800001000": ErrProcessingError, // Ambiguous / still processing (not a success code)
		// DP00800001001 is Success per Airtel spec; intentionally absent from the error map.
		"DP00800001002": ErrPinTimeout,         // Incorrect Pin
		"DP00800001003": ErrDailyLimitExceeded, // Withdrawal amount limit exceeded
		"DP00800001004": ErrProcessingError,    // Invalid Amount
		"DP00800001005": ErrProcessingError,    // Transaction ID invalid / user didn't enter pin
		"DP00800001006": ErrProcessingError,    // In process
		"DP00800001007": ErrInsufficientFunds,  // Not enough balance
		"DP00800001008": ErrProcessingError,    // Refused
		"DP00800001009": ErrAuthFailed,
		"DP00800001010": ErrProcessingError, // Transaction not permitted to Payee
		"DP00800001012": ErrInvalidShortCode,
		"DP00800001013": ErrProcessingError,
		"DP00800001024": ErrTimeout, // Transaction Timed Out
		// Disbursement codes (DP009...)
		// DP00900001001 is Success per Airtel spec; intentionally absent from the error map.
		"DP00900001003": ErrDailyLimitExceeded, // Maximum transaction limit reached
		"DP00900001004": ErrProcessingError,    // Invalid Amount
		"DP00900001007": ErrInsufficientFunds,  // Insufficient Funds
		"DP00900001008": ErrTimeout,
		"DP00900001009": ErrProcessingError,    // Invalid Initiatee
		"DP00900001010": ErrProcessingError,    // User not allowed
		"DP00900001012": ErrInvalidPhoneNumber, // Invalid mobile number
		"DP00900001014": ErrTimeout,            // Transaction Timed Out
		"DP00900001017": ErrDuplicate,          // Duplicate Transaction Id
		// ESB / common OpenAPI codes
		"ESB000001": ErrProcessingError,
		"ESB000004": ErrAuthFailed,
		"ESB000008": ErrInvalidPhoneNumber,
		"ESB000011": ErrProcessingError,
		"ESB000014": ErrDuplicate,
		"ESB000033": ErrInvalidPhoneNumber, // Invalid MSISDN Length
		"ESB000034": ErrInsufficientFunds,  // Invalid Country Name
		"ESB000035": ErrProcessingError,    // Invalid Currency Code
		"ESB000036": ErrInvalidPhoneNumber, // Invalid MSISDN Length / doesn't start with 0
		"ESB000039": ErrProcessingError,    // Vendor not configured for country
		"ESB000041": ErrDuplicate,          // External Transaction ID already exists
		"ESB000045": ErrProcessingError,
		// Common ROUTER codes
		"ROUTER007": ErrAuthFailed,
		"ROUTER115": ErrPinTimeout,
		"ROUTER116": ErrPinTimeout,
		"ROUTER117": ErrTimeout,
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
