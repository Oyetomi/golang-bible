package contracts

// The commands in this file belong to the part that talks to the card network. It
// does what they ask, so it decides what it needs to be told.

// PassEvidenceOn asks for a dispute's evidence to be given to the card network.
type PassEvidenceOn struct {
	DisputeID string `json:"dispute_id"`
}

// CommandName implements messaging.Command.
func (PassEvidenceOn) CommandName() string { return "network.pass_evidence_on" }
