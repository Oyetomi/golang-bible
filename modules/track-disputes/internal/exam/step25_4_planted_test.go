package exam

import (
	"slices"
	"testing"
	"time"
)

// An exam that has never found anything proves nothing. So here is one mistake for each
// promise, and Check has to find every one of them.
func TestCheckFindsPlantedMistakes(t *testing.T) {
	opened := time.Date(2027, time.May, 3, 9, 0, 0, 0, time.UTC)
	// D-1 was answered and won. D-2 got no answer. D-3 is still open.
	good := func() End {
		return End{
			At: opened.AddDate(0, 0, 8),
			Notes: []Note{
				{Asked: Open, About: "P-1", Answer: Yes}, {Asked: Open, About: "P-2", Answer: Yes}, {Asked: Open, About: "P-3", Answer: Unknown},
				{Asked: Evidence, About: "D-1", Text: "signed for", Answer: Yes},
			},
			Disputes: []Dispute{
				{ID: "D-1", Merchant: "M-4", Payment: "P-1", Case: "88-1", Cents: 4250, Status: "won", Round: 1, Evidence: "signed for", DueAt: opened.AddDate(0, 0, 7), ClosedAt: opened.AddDate(0, 0, 5)},
				{ID: "D-2", Merchant: "M-4", Payment: "P-2", Case: "88-2", Cents: 900, Status: "expired", Round: 1, DueAt: opened.AddDate(0, 0, 7), ClosedAt: opened.AddDate(0, 0, 7)},
				{ID: "D-3", Merchant: "M-9", Payment: "P-3", Cents: 500, Status: "needs_evidence", Round: 1, DueAt: opened.AddDate(0, 0, 14)},
			},
			Entries: planted(),
			Messages: []Message{
				{ID: "m-1", Subject: "event.disputes.dispute_opened", About: "D-1", Left: true},
				{ID: "m-2", Subject: "command.network.pass_evidence_on", About: "D-1", Left: true},
			},
			Archive:   map[string]bool{"m-1": true},
			Board:     map[string]BoardRow{"D-1": {"won", 0}, "D-2": {"expired", 0}, "D-3": {"needs_evidence", 500}},
			Mail:      []Mail{{"M-4", "Dispute D-1: won"}, {"M-4", "Dispute D-2: closed without your answer"}},
			AtNetwork: map[string][]string{"88-1": {"signed for"}},
		}
	}
	if found := Check(good()); len(found) > 0 {
		t.Fatalf("nothing is wrong yet, and Check found %v", found)
	}
	for _, c := range []struct {
		promise, name string
		plant         func(*End)
	}{
		{KeepsWord, "an answer that we said yes to is gone", func(e *End) { e.Disputes[0].Evidence = "" }},
		{NothingNew, "a dispute is there that nobody asked for", func(e *End) { e.Notes = e.Notes[1:] }},
		{Money, "money was booked twice", func(e *End) { e.Entries = append(e.Entries, e.Entries[0]) }},
		{Letters, "the last letter never came", func(e *End) { e.Mail = e.Mail[:1] }},
		{Messages, "an event isn't in the archive", func(e *End) { delete(e.Archive, "m-1") }},
		{Messages, "a message never left the outbox", func(e *End) { e.Messages[1].Left = false }},
		{Messages, "a listener has given up, and it wasn't our fault", func(e *End) { e.Dead = []Letter{{"D-1", "no such dispute"}} }},
		{Board, "our staff see an old status", func(e *End) { e.Board["D-1"] = BoardRow{"evidence_sent", 4250} }},
		{Deadlines, "nobody closed a round that was due", func(e *End) { e.At = opened.AddDate(0, 0, 15) }},
		{Deadlines, "a round was closed before its time", func(e *End) { e.Disputes[1].ClosedAt = opened.AddDate(0, 0, 6) }},
		{Network, "the evidence arrived twice", func(e *End) { e.AtNetwork["88-1"] = []string{"signed for", "signed for"} }},
		{Network, "a notice is still in the mailbox", func(e *End) { e.Notices = 1 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := good()
			c.plant(&e)
			found := Check(e)
			if !slices.ContainsFunc(found, func(b Breach) bool { return b.Promise == c.promise }) {
				t.Errorf("Check found %v; want a breach of %q", found, c.promise)
			}
		})
	}
}

// planted returns the books that belong to the three disputes.
func planted() []Entry {
	hold := func(id, merchant string, cents int64) Entry {
		return Entry{id, 1, "hold", map[string]int64{"merchant/" + merchant: cents, "held/" + merchant: -cents}}
	}
	return []Entry{
		hold("D-1", "M-4", 4250), hold("D-2", "M-4", 900), hold("D-3", "M-9", 500),
		{"D-1", 1, "won", map[string]int64{"held/M-4": 4250, "merchant/M-4": -4250}},
		{"D-2", 1, "expired", map[string]int64{"held/M-4": 900, "network": -900}},
	}
}
