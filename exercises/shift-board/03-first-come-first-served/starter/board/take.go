package board

import "errors"

var (
	ErrNotFound = errors.New("no such shift")
	ErrTaken    = errors.New("the shift is already taken")
)

// Take gives an open shift to one person and returns it. It answers ErrNotFound
// or ErrTaken when it can't, and it refuses an empty name.
func (b *Board) Take(id int, name string) (Shift, error) {
	// TODO
	return Shift{}, ErrNotFound
}
