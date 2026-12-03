// Package bogus provides an in-memory test double implementing [paykit.Gateway]
// and [paykit.Disburser] for deterministic local development and automated tests
// without external credentials or network calls.
//
// # Deterministic Simulation Rules
//
// [Client.Charge] and [Client.Disburse] determine the outcome from the last two
// digits (cents) of the request amount:
//
//   - 00 ([SuffixSuccess]): returns [paykit.StatusSuccess] (Success: true).
//   - 02 ([SuffixPinTimeout]): simulates customer Personal Identification Number
//     (PIN) timeout in Charge, returning [paykit.StatusTimeout] (Success: false).
//   - 05 ([SuffixUserCancelled]): simulates customer cancellation in Charge,
//     returning [paykit.StatusCancelled] (Success: false).
//   - 50 ([SuffixInsufficientFunds]): simulates insufficient balance in
//     Disburse, returning [paykit.StatusFailed] (Success: false).
//   - Any other suffix: returns [paykit.StatusProcessing] (Success: true).
//
// [Client.QueryStatus] and [Client.Refund] determine the outcome from
// TransactionID: any ID starting with "fail" returns [paykit.StatusFailed]
// (Success: false), and any other non-empty ID returns [paykit.StatusSuccess]
// (Success: true).
//
// # Registry and Concurrency
//
// Importing bogus automatically registers the "bogus" factory with
// [paykit.Register] so it can be resolved via [paykit.Get]("bogus"), or
// constructed directly with [New]. [Client] is stateless and safe for
// concurrent use by multiple goroutines.
package bogus
