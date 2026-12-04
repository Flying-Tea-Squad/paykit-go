package telco

import "fmt"

// kenyanTelcoPrefixes maps 3-digit Kenyan national mobile prefixes (after the
// 254 country code) to their Communication Authority of Kenya (CA) assigned
// telco operator.
//
// Note on Mobile Number Portability (MNP): Kenya supports MNP, which allows
// subscribers to port their numbers between operators while retaining their
// original prefix. Prefix-based lookup reflects original CA allocations and
// cannot detect ported numbers without an external HLR/MNP query.
var kenyanTelcoPrefixes = buildPrefixTable()

func buildPrefixTable() map[string]Telco {
	table := make(map[string]Telco, 93)

	// Safaricom CA prefix allocations:
	// 070x-072x, 0740-0743, 0745-0748, 0757-0759, 0768-0769, 079x, 0110-0115.
	addPrefixRange(table, 700, 729, TelcoSafaricom)
	addPrefixRange(table, 740, 743, TelcoSafaricom)
	addPrefixRange(table, 745, 748, TelcoSafaricom)
	addPrefixRange(table, 757, 759, TelcoSafaricom)
	addPrefixRange(table, 768, 769, TelcoSafaricom)
	addPrefixRange(table, 790, 799, TelcoSafaricom)
	addPrefixRange(table, 110, 115, TelcoSafaricom)

	// Airtel Kenya CA prefix allocations:
	// 073x, 0750-0756, 078x, 0100-0106.
	addPrefixRange(table, 730, 739, TelcoAirtel)
	addPrefixRange(table, 750, 756, TelcoAirtel)
	addPrefixRange(table, 780, 789, TelcoAirtel)
	addPrefixRange(table, 100, 106, TelcoAirtel)

	return table
}

func addPrefixRange(table map[string]Telco, start, end int, operator Telco) {
	for p := start; p <= end; p++ {
		table[fmt.Sprintf("%03d", p)] = operator
	}
}
