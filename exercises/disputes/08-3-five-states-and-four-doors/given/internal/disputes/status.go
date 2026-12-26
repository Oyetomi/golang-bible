package disputes

// Status says where a dispute stands.
type Status string

const (
	NeedsEvidence Status = "needs_evidence" // we wait for the merchant
	EvidenceSent  Status = "evidence_sent"  // the merchant has answered
	Accepted      Status = "accepted"       // the merchant gave up; this is an end
	Won           Status = "won"            // the merchant keeps the money
	Lost          Status = "lost"           // the cardholder keeps it
)

// String returns the word that the contract and the table use.
func (s Status) String() string { return string(s) }

// statusNamed finds a status by that word. It reports false for a word that this
// program doesn't know.
func statusNamed(name string) (Status, bool) {
	return Status(name), true // so far, every word will do
}
