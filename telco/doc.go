// Package telco provides Kenyan MSISDN prefix detection and automatic payment
// gateway routing between mobile money operators (Safaricom M-Pesa and Airtel
// Money).
//
// # Operator Detection
//
// [DetectTelco] normalizes a Kenyan phone number via
// [github.com/Flying-Tea-Squad/paykit-go.FormatKenyanPhone] and maps its
// 3-digit national prefix to [TelcoSafaricom], [TelcoAirtel], or [TelcoUnknown]
// based on Communication Authority of Kenya (CA) prefix allocations.
//
// Because Kenya supports Mobile Number Portability (MNP), prefix-based lookup
// reflects original CA allocations and cannot detect numbers that have been
// ported to another operator without an external HLR/MNP query.
//
// # Multi-Telco Routing
//
// [Router] wraps operator-specific [github.com/Flying-Tea-Squad/paykit-go.Gateway]
// implementations and dispatches requests automatically:
//
//   - [Router.Charge] and [Router.Disburse] inspect req.Phone with [DetectTelco]
//     and route to the matching operator gateway (or the [WithFallback] gateway).
//   - [Router.QueryStatus] and [Router.Refund] route via req.Metadata["telco"]
//     because status and refund requests do not carry a phone number.
//   - [Router.ResolveGateway] exposes the underlying gateway selection for custom
//     workflows.
//
// [Router] is safe for concurrent use by multiple goroutines.
package telco
