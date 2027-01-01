package contracts

// The commands in this file belong to the part that talks to the card network. It
// does what they ask, so it decides what it needs to be told.

// PassEvidenceOn asks for a dispute's evidence to be given to the card network.
type PassEvidenceOn struct {
	DisputeID string `json:"dispute_id"`
}

// CommandName implements messaging.Command.
func (PassEvidenceOn) CommandName() string { return "network.pass_evidence_on" }

// EvidencePassedOn: the card network has the evidence for this round, and said so.
type EvidencePassedOn struct {
	DisputeID string `json:"dispute_id"`
	Round     int    `json:"round"`
}

// EventName implements messaging.Event.
func (EvidencePassedOn) EventName() string { return "network.evidence_passed_on" }

// About names the dispute this event belongs to.
func (e EvidencePassedOn) About() string { return e.DisputeID }
