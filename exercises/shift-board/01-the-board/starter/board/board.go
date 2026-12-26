// Package board holds the rules of the café's shift board. It knows nothing
// about HTTP.
package board

// A Shift is one piece of work for one person.
type Shift struct {
	ID      int
	Day     string // such as "Saturday"
	Role    string // such as "barista"
	TakenBy string // empty while the shift is open
}

// A Board keeps shifts in the order they were added. It is safe for many
// goroutines.
type Board struct {
	// TODO: what must the board remember, and what guards it?
}

// New returns an empty board.
func New() *Board { return &Board{} }

// Add puts an open shift on the board and returns it with its id. The first id
// is 1. It refuses an empty day or role.
func (b *Board) Add(day, role string) (Shift, error) {
	// TODO
	return Shift{}, nil
}

// List returns a copy of every shift, in the order they were added.
func (b *Board) List() []Shift {
	// TODO
	return nil
}
