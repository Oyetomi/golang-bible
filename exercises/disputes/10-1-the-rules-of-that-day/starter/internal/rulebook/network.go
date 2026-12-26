package rulebook

import "time"

// Network is our copy of the network's rules. A change of the rules is a new edition
// at the end. An old edition stays as it is, because disputes were opened under it.
//
// Idris, who looks after the contract with the network, reads every change of this
// file before it goes out.
var Network = Book{
	{From: startOfDay(2026, time.January, 1), Rules: map[string]Rule{
		"goods_not_received": {Days: 24, SecondRoundDays: 10, Evidence: []string{"a courier record", "a signature"}},
		"not_as_described":   {Days: 26, SecondRoundDays: 10, Evidence: []string{"the description in the shop", "photos of the goods"}},
		"duplicate":          {Days: 18, Evidence: []string{"both orders"}},
		"processing_error":   {Days: 12, Evidence: []string{"the receipt"}},
	}},
	{From: startOfDay(2027, time.April, 1), Rules: map[string]Rule{
		"goods_not_received": {Days: 20, SecondRoundDays: 6, Evidence: []string{"a courier record", "a signature"}},
		"not_as_described":   {Days: 26, SecondRoundDays: 6, Evidence: []string{"the description in the shop", "photos of the goods"}},
		"duplicate":          {Days: 18, Evidence: []string{"both orders"}},
		"processing_error":   {Days: 8, Evidence: []string{"the receipt", "the terminal's log"}},
	}},
}
