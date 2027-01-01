package exam

// An Entry is one entry in the books, as the database has it at the end. As in chapter 12,
// a minus is money that we owe.
type Entry struct {
	Dispute string
	Round   int
	Reason  string           // hold, won, lost, accepted, expired or our fault
	Lines   map[string]int64 // cents by account, such as held/M-4
}

// A Pass is one piece of evidence that reached the card network.
type Pass struct {
	Case  string
	Round int
}
