package board

import (
	"errors"
	"slices"
)

var (
	ErrNotFound = errors.New("no such shift")
	ErrTaken    = errors.New("the shift is already taken")
)

// Take gives an open shift to one person and returns it. It answers ErrNotFound
// or ErrTaken when it can't, and it refuses an empty name.
func (b *Board) Take(id int, name string) (Shift, error) {
	if name == "" {
		return Shift{}, errors.New("taking a shift needs a name")
	}
	// The lock stays on from the check to the write, so nobody gets in between.
	b.mu.Lock()
	defer b.mu.Unlock()
	i := slices.IndexFunc(b.shifts, func(s Shift) bool { return s.ID == id })
	if i < 0 {
		return Shift{}, ErrNotFound
	}
	if b.shifts[i].TakenBy != "" {
		return Shift{}, ErrTaken
	}
	b.shifts[i].TakenBy = name
	return b.shifts[i], nil
}
