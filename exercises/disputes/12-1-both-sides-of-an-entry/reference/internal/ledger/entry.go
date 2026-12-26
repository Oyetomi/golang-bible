package ledger

import "slices"

// An account is a place in the books where an amount can stand. The signs are those of
// Part 3: a minus means that we owe it to somebody.
type account string

// What stands on the first three belongs to one merchant.
func merchantOf(m string) account { return account("merchant/" + m) } // minus: we owe it to them
func heldOf(m string) account     { return account("held/" + m) }     // minus: theirs too, if they win
func earlyOf(m string) account    { return account("early/" + m) }    // plus: they've had it early

const (
	// When a dispute opens, the network takes its amount from our bank account. Whoever
	// reads the bank's statements books that as a plus: it's a claim, because we may
	// get it back. A lost dispute takes the claim away.
	network account = "network"
	// What disputes have cost Meridian itself.
	meridian account = "meridian"
)

// A line changes one account. The lines of an entry add up to zero.
type line struct {
	account account
	minor   int64
}

// openAmounts is what the books say about a round that hasn't ended.
type openAmounts struct{ held, early int64 }

// hold keeps the disputed amount away from the merchant.
func hold(m string, amount int64) []line {
	return []line{{merchantOf(m), amount}, {heldOf(m), -amount}}
}

// earlyCredit gives the merchant some of it before the outcome.
func earlyCredit(m string, amount int64) []line {
	return []line{{earlyOf(m), amount}, {merchantOf(m), -amount}}
}

// release ends a round that the merchant has won. What they've had early is a part of
// what they get.
func release(m string, open openAmounts) []line {
	return entry(
		line{heldOf(m), open.held},
		line{earlyOf(m), -open.early},
		line{merchantOf(m), open.early - open.held},
	)
}

// loss ends a round that has cost the merchant the money. What was held is gone, and
// what they've had early comes back.
func loss(m string, open openAmounts) []line {
	return entry(
		line{heldOf(m), open.held},
		line{network, -open.held},
		line{earlyOf(m), -open.early},
		line{merchantOf(m), open.early},
	)
}

// ourFault gives the merchant a loss back, because it was Meridian's.
func ourFault(m string, amount int64) []line {
	return []line{{meridian, amount}, {merchantOf(m), -amount}}
}

// entry leaves out the lines that change nothing.
func entry(lines ...line) []line {
	return slices.DeleteFunc(lines, func(l line) bool { return l.minor == 0 })
}
