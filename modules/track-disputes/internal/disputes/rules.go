package disputes

import (
	"fmt"
	"slices"
	"time"

	"meridian/internal/rulebook"
)

// EvidenceWanted returns what the network wants to see for this dispute, or nothing
// when we don't know.
func (d Dispute) EvidenceWanted() []string {
	edition, err := d.edition()
	if err != nil {
		return nil
	}
	return slices.Clone(edition.Rules[d.reason].Evidence)
}

// start returns when the first round was opened. For a dispute from before we kept the
// network's moment, that's when we opened it.
func (d Dispute) start() time.Time {
	if d.caseAt.IsZero() {
		return d.openedAt
	}
	return d.caseAt
}

// edition returns the rules that this dispute was opened under.
func (d Dispute) edition() (rulebook.Edition, error) {
	edition, found := rulebook.Network.Named(d.rulesFrom)
	if d.rulesFrom == "" {
		edition, found = rulebook.Network.On(d.start())
	}
	if !found { // a newer program can have opened it, with rules that this one hasn't got
		return rulebook.Edition{}, fmt.Errorf("dispute %s was opened under the rules from %q, and this program doesn't have those", d.id, d.rulesFrom)
	}
	return edition, nil
}
