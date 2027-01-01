package exam

import (
	"slices"
	"strings"
	"time"
)

// An End is all that we look at when the system has come to rest.
type End struct {
	At        time.Time
	Notes     []Note
	Disputes  []Dispute
	Entries   []Entry
	Messages  []Message
	Dead      []Letter            // what lies in DEAD, for a person to look at
	Archive   map[string]bool     // the IDs of the events in the archive
	Board     map[string]BoardRow // by dispute
	Mail      []Mail              // as the mail server got it
	AtNetwork map[string][]string // the evidence that the card network has, by case
	Notices   int                 // what's left in its mailbox
	Following int                 // rounds that the chase hasn't finished
}

// A Message is a row of the outbox.
type Message struct {
	ID, Subject, About string
	Left               bool // the broker has given a receipt for it
}

// A BoardRow is what our staff see.
type BoardRow struct {
	Status string
	Held   int64
}

// A Letter is a message that a listener has given up on.
type Letter struct{ About, Why string }

// Mail is a letter to a merchant that has arrived at the mail server.
type Mail struct{ Merchant, Subject string }

// Check looks at every promise and returns what is broken.
func Check(e End) []Breach {
	passed := map[Pass]bool{}
	for _, d := range e.Disputes {
		for round, text := range e.answers(d) {
			if text != "" && slices.Contains(e.AtNetwork[d.Case], text) {
				passed[Pass{d.Case, round + 1}] = true
			}
		}
	}
	return slices.Concat(
		Kept(e.Notes, e.Disputes), Books(e.Disputes, e.Entries, passed),
		e.mail(), e.messages(), e.board(), e.deadlines(), e.network(),
	)
}

// answers returns the evidence of each round, the first one first.
func (e End) answers(d Dispute) []string {
	if d.Round == 2 {
		return []string{d.FirstEvidence, d.Evidence}
	}
	return []string{d.Evidence}
}

// endings returns the subjects of the letters that say how a dispute ended.
func endings(d Dispute) (subjects []string) {
	if d.Round == 2 {
		subjects = append(subjects, "Dispute "+d.ID+": won") // or there wouldn't be a second round
	}
	switch d.Status {
	case "won", "lost":
		subjects = append(subjects, "Dispute "+d.ID+": "+d.Status)
	case "expired":
		subjects = append(subjects, "Dispute "+d.ID+": closed without your answer")
	}
	return subjects
}

// mail looks for too few letters. One that came twice is no breach: chapter 17 promised at
// least one, because a mail server can't be asked what it has got.
func (e End) mail() (found []Breach) {
	got := map[Mail]int{}
	for _, m := range e.Mail {
		got[m]++
	}
	for _, d := range e.Disputes {
		for _, subject := range endings(d) {
			m := Mail{d.Merchant, subject}
			if got[m]--; got[m] < 0 {
				found = append(found, breach(Letters, "%s never got the letter %q", d.Merchant, subject))
			}
		}
	}
	return found
}

// Twice counts the letters that say how a dispute ended and came more often than needed.
func (e End) Twice() (n int) {
	for _, m := range e.Mail {
		if strings.HasSuffix(m.Subject, ": won") || strings.HasSuffix(m.Subject, ": lost") || strings.HasSuffix(m.Subject, " your answer") {
			n++
		}
	}
	for _, d := range e.Disputes {
		n -= len(endings(d))
	}
	return max(n, 0)
}

func (e End) messages() (found []Breach) {
	for _, m := range e.Messages {
		switch {
		case !m.Left:
			found = append(found, breach(Messages, "%s about %s is still in the outbox", m.Subject, m.About))
		case strings.HasPrefix(m.Subject, "event.") && !e.Archive[m.ID]:
			found = append(found, breach(Messages, "%s about %s left, and the archive doesn't have it", m.Subject, m.About))
		}
	}
	// A letter in DEAD is right when we were too late for the card network. Then Meridian
	// pays, and a person has to hear of it.
	ours := map[string]bool{}
	for _, entry := range e.Entries {
		if entry.Reason == "our fault" {
			ours[entry.Dispute] = true
		}
	}
	for _, l := range e.Dead {
		if !ours[l.About] {
			found = append(found, breach(Messages, "a listener has given up on %s: %s", l.About, l.Why))
		}
	}
	return found
}

func (e End) board() (found []Breach) {
	for _, d := range e.Disputes {
		held := d.Cents
		if !d.ClosedAt.IsZero() {
			held = 0
		}
		if got := e.Board[d.ID]; got.Status != d.Status || got.Held != held {
			found = append(found, breach(Board, "%s is %s with %d cents held, and our staff see %q and %d", d.ID, d.Status, held, got.Status, got.Held))
		}
	}
	return found
}

func (e End) deadlines() (found []Breach) {
	for _, d := range e.Disputes {
		switch {
		case d.Status == "needs_evidence" && d.DueAt.Before(e.At):
			found = append(found, breach(Deadlines, "%s was due at %v, and it's still waiting", d.ID, d.DueAt))
		case d.Status == "expired" && d.ClosedAt.Before(d.DueAt):
			found = append(found, breach(Deadlines, "%s was closed %v too early", d.ID, d.DueAt.Sub(d.ClosedAt)))
		}
	}
	if e.Following > 0 {
		found = append(found, breach(Deadlines, "%d rounds are still being followed, and all of them are over", e.Following))
	}
	return found
}

func (e End) network() (found []Breach) {
	for _, d := range e.Disputes {
		if d.Case == "" {
			continue
		}
		there := e.AtNetwork[d.Case]
		for i, text := range there {
			if slices.Contains(there[:i], text) {
				found = append(found, breach(Network, "case %s has %q twice", d.Case, text))
			}
			if !slices.Contains(e.answers(d), text) {
				found = append(found, breach(Network, "case %s has %q, and that isn't the evidence of %s", d.Case, text, d.ID))
			}
		}
	}
	if e.Notices > 0 {
		found = append(found, breach(Network, "%d notices are left in the mailbox", e.Notices))
	}
	return found
}
