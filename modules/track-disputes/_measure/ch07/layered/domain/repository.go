package domain

import (
	"context"
	"errors"
)

// ErrNotFound means that no template has the id.
var ErrNotFound = errors.New("there is no template with this id")

// A Repository keeps templates.
type Repository interface {
	// Add keeps a new template and returns it with its id.
	Add(ctx context.Context, t Template) (Template, error)
	// Get returns ErrNotFound when no template has the id.
	Get(ctx context.Context, id string) (Template, error)
	// List returns every template, in the order they were added.
	List(ctx context.Context) ([]Template, error)
	// Update runs change on the stored template and keeps the result. Nobody
	// else can change it in between. On an error it stays as it was.
	Update(ctx context.Context, id string, change func(*Template) error) (Template, error)
	// Remove returns ErrNotFound when no template has the id.
	Remove(ctx context.Context, id string) error
}
