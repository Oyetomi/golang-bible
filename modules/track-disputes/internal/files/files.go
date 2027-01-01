// Package files keeps files for the rest of the program. Everybody else sees names and
// contents, and not where the files lie. Today that's a folder. Tomorrow it can be a
// file store that somebody else runs.
package files

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrNotFound means that there is no file with this name.
	ErrNotFound = errors.New("no such file")
	// ErrName means that something can't be the name of a file.
	ErrName = errors.New("not a name for a file")
)

// A Store keeps files.
type Store interface {
	// Save writes a file, whole or not at all. An older one with this name is replaced.
	Save(ctx context.Context, name string, content []byte) error
	// Open returns what is in a file.
	Open(ctx context.Context, name string) ([]byte, error)
	// List returns all files that are whole.
	List(ctx context.Context) ([]File, error)
	// Delete takes a file away. When there is none, that's fine.
	Delete(ctx context.Context, name string) error
}

// A File is an entry in a list.
type File struct {
	Name    string
	Size    int64
	SavedAt time.Time
}
