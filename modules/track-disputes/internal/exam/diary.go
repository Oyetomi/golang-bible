// Package exam checks from the outside whether Meridian keeps its promises. It compares
// what callers were told with what is there when everything has come to rest.
//
// It uses nothing of the parts that it checks. If it added up money with the ledger's own
// functions, a mistake in them would be made on both sides, and nobody would notice.
package exam

import "sync"

// An Ask is what a caller wanted.
type Ask string

const (
	Open     Ask = "open a dispute"
	Evidence Ask = "send evidence"
	GiveUp   Ask = "give up"
	Outcome  Ask = "record the outcome"
)

// A Note is one request and what its caller knew afterwards. A caller who tries again
// makes another note.
type Note struct {
	Asked  Ask
	About  string // the payment when somebody opens a dispute, and otherwise the dispute
	Text   string // the evidence, or won or lost
	Answer Answer
}

// A Diary has the notes of all callers. It's kept outside of the system, so it's still
// right when the system isn't.
type Diary struct {
	mu    sync.Mutex
	notes []Note
}

// Add writes a note.
func (d *Diary) Add(n Note) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.notes = append(d.notes, n)
}

// Notes returns all of them, the oldest first.
func (d *Diary) Notes() []Note {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Note(nil), d.notes...)
}
