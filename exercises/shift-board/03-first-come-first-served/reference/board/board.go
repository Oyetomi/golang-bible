// Package board holds the rules of the café's shift board. It knows nothing
// about HTTP.
package board

import (
	"errors"
	"slices"
	"sync"
)

// A Shift is one piece of work for one person.
type Shift struct {
	ID      int    `json:"id"`
	Day     string `json:"day"`      // such as "Saturday"
	Role    string `json:"role"`     // such as "barista"
	TakenBy string `json:"taken_by"` // empty while the shift is open
}

// A Board keeps shifts in the order they were added. It is safe for many
// goroutines.
type Board struct {
	mu     sync.Mutex // guards shifts
	shifts []Shift
}

// New returns an empty board.
func New() *Board { return &Board{} }

// Add puts an open shift on the board and returns it with its id. The first id
// is 1. It refuses an empty day or role.
func (b *Board) Add(day, role string) (Shift, error) {
	if day == "" || role == "" {
		return Shift{}, errors.New("a shift needs a day and a role")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s := Shift{ID: len(b.shifts) + 1, Day: day, Role: role}
	b.shifts = append(b.shifts, s)
	return s, nil
}

// List returns a copy of every shift, in the order they were added.
func (b *Board) List() []Shift {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.shifts)
}
