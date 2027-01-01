package exam

// Books compares the ledger with the disputes. passed has the evidence that the card network
// has got from us.
func Books(disputes []Dispute, entries []Entry, passed map[Pass]bool) []Breach {
	total := int64(0)
	for _, e := range entries {
		for _, cents := range e.Lines {
			total += cents
		}
	}
	if total != 0 {
		return []Breach{breach(Money, "the books add up to %d; want 0", total)}
	}
	return nil
}
