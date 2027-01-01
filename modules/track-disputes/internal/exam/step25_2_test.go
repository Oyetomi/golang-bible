package exam

import (
	"slices"
	"strings"
	"testing"
)

func TestKept(t *testing.T) {
	d := func(id, payment, status, evidence string) Dispute {
		return Dispute{ID: id, Merchant: "M-4", Payment: payment, Cents: 4250, Status: status, Round: 1, Evidence: evidence}
	}
	for _, c := range []struct {
		name     string
		notes    []Note
		disputes []Dispute
		promise  string // the one that is broken, or empty
		names    string // what a breach has to name
	}{
		{
			name:     "all is well: two yeses, two disputes",
			notes:    []Note{{Open, "P-1", "", Yes}, {Open, "P-2", "", Yes}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", ""), d("D-2", "P-2", "needs_evidence", "")},
		},
		{
			name:     "one dispute is lost, and one that got no answer is there: the number is right, and a promise is broken",
			notes:    []Note{{Open, "P-1", "", Yes}, {Open, "P-2", "", Yes}, {Open, "P-3", "", Unknown}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", ""), d("D-3", "P-3", "needs_evidence", "")},
			promise:  KeepsWord, names: "P-2",
		},
		{
			name:  "a request without an answer may have changed nothing",
			notes: []Note{{Open, "P-1", "", Unknown}},
		},
		{
			name:     "a dispute that was refused is there",
			notes:    []Note{{Open, "P-1", "", No}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", "")},
			promise:  NothingNew, names: "P-1",
		},
		{
			name:     "one yes, and two disputes about the same payment",
			notes:    []Note{{Open, "P-1", "", Yes}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", ""), d("D-2", "P-1", "needs_evidence", "")},
			promise:  NothingNew, names: "P-1",
		},
		{
			name:     "Acme was told that its evidence is kept, and it's gone",
			notes:    []Note{{Open, "P-1", "", Yes}, {Evidence, "D-1", "courier record", Yes}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", "")},
			promise:  KeepsWord, names: "D-1",
		},
		{
			name:     "no answer, a second try, and a refusal because it was there already",
			notes:    []Note{{Open, "P-1", "", Yes}, {Evidence, "D-1", "courier record", Unknown}, {Evidence, "D-1", "courier record", No}},
			disputes: []Dispute{d("D-1", "P-1", "evidence_sent", "courier record")},
		},
		{
			name:     "the evidence of one dispute is with another one",
			notes:    []Note{{Open, "P-1", "", Yes}, {Open, "P-2", "", Yes}, {Evidence, "D-1", "courier record", Unknown}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", ""), d("D-2", "P-2", "evidence_sent", "courier record")},
			promise:  NothingNew, names: "D-2",
		},
		{
			name:  "the evidence of the first round is still there in the second",
			notes: []Note{{Open, "P-1", "", Yes}, {Evidence, "D-1", "courier record", Yes}},
			disputes: []Dispute{{ID: "D-1", Merchant: "M-4", Payment: "P-1", Cents: 4250, Status: "needs_evidence", Round: 2,
				FirstEvidence: "courier record"}},
		},
		{
			name:     "Acme gave up and was told that it's done, and the dispute is still open",
			notes:    []Note{{Open, "P-1", "", Yes}, {GiveUp, "D-1", "", Yes}},
			disputes: []Dispute{d("D-1", "P-1", "needs_evidence", "")},
			promise:  KeepsWord, names: "D-1",
		},
		{
			name:     "a dispute was given up, and nobody asked for that",
			notes:    []Note{{Open, "P-1", "", Yes}},
			disputes: []Dispute{d("D-1", "P-1", "accepted", "")},
			promise:  NothingNew, names: "D-1",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Kept(c.notes, c.disputes)
			if c.promise == "" {
				if len(got) != 0 {
					t.Errorf("every promise is kept, and Kept found %v; want nothing", got)
				}
				return
			}
			if !slices.ContainsFunc(got, func(b Breach) bool { return b.Promise == c.promise && strings.Contains(b.What, c.names) }) {
				t.Errorf("the promise %q is broken for %s, and Kept found %v", c.promise, c.names, got)
			}
		})
	}
}
