// Package telcoprefix holds the canonical Communication Authority of Kenya (CA)
// mobile prefix allocation table shared by paykit and paykit/telco.
package telcoprefix

import "fmt"

// Operator identifies the mobile network operator assigned to a Kenyan MSISDN prefix.
type Operator string

const (
	// OperatorSafaricom identifies Safaricom PLC (M-Pesa).
	OperatorSafaricom Operator = "safaricom"

	// OperatorAirtel identifies Airtel Networks Kenya (Airtel Money).
	OperatorAirtel Operator = "airtel"

	// OperatorUnknown identifies a prefix not assigned to Safaricom or Airtel.
	OperatorUnknown Operator = "unknown"
)

// kenyanPrefixes maps 3-digit Kenyan national mobile prefixes (after the
// 254 country code) to their Communication Authority of Kenya (CA) assigned
// telco operator.
//
// Note on Mobile Number Portability (MNP): Kenya supports MNP, which allows
// subscribers to port their numbers between operators while retaining their
// original prefix. Prefix-based lookup reflects original CA allocations and
// cannot detect ported numbers without an external HLR/MNP query.
var kenyanPrefixes = buildPrefixTable()

// Lookup resolves a 3-digit Kenyan national mobile prefix (after the 254 country
// code) to its CA-assigned operator. Unassigned prefixes return OperatorUnknown, false.
func Lookup(prefix string) (Operator, bool) {
	if operator, ok := kenyanPrefixes[prefix]; ok {
		return operator, true
	}
	return OperatorUnknown, false
}

func buildPrefixTable() map[string]Operator {
	table := make(map[string]Operator, 93)

	// Safaricom CA prefix allocations:
	// 070x-072x, 0740-0743, 0745-0748, 0757-0759, 0768-0769, 079x, 0110-0115.
	addPrefixRange(table, 700, 729, OperatorSafaricom)
	addPrefixRange(table, 740, 743, OperatorSafaricom)
	addPrefixRange(table, 745, 748, OperatorSafaricom)
	addPrefixRange(table, 757, 759, OperatorSafaricom)
	addPrefixRange(table, 768, 769, OperatorSafaricom)
	addPrefixRange(table, 790, 799, OperatorSafaricom)
	addPrefixRange(table, 110, 115, OperatorSafaricom)

	// Airtel Kenya CA prefix allocations:
	// 073x, 0750-0756, 078x, 0100-0106.
	addPrefixRange(table, 730, 739, OperatorAirtel)
	addPrefixRange(table, 750, 756, OperatorAirtel)
	addPrefixRange(table, 780, 789, OperatorAirtel)
	addPrefixRange(table, 100, 106, OperatorAirtel)

	return table
}

func addPrefixRange(table map[string]Operator, start, end int, operator Operator) {
	for p := start; p <= end; p++ {
		table[fmt.Sprintf("%03d", p)] = operator
	}
}
