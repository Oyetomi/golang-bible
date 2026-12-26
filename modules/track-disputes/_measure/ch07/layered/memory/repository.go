// Package memory is a domain.Repository that keeps templates in memory.
package memory

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"measure/layered/domain"
)

// A Repository is safe for many goroutines.
type Repository struct {
	mu   sync.Mutex        // guards the fields below
	list []domain.Template // in the order they were added
	last int               // the number in the newest id
}

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) Add(_ context.Context, t domain.Template) (domain.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last++
	t = t.WithID("T-" + strconv.Itoa(r.last))
	r.list = append(r.list, t)
	return t, nil
}

func (r *Repository) Get(_ context.Context, id string) (domain.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.find(id)
	if i < 0 {
		return domain.Template{}, domain.ErrNotFound
	}
	return r.list[i], nil
}

func (r *Repository) List(context.Context) ([]domain.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.list), nil
}

func (r *Repository) Update(_ context.Context, id string, change func(*domain.Template) error) (domain.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.find(id)
	if i < 0 {
		return domain.Template{}, domain.ErrNotFound
	}
	t := r.list[i]
	if err := change(&t); err != nil {
		return domain.Template{}, err
	}
	r.list[i] = t
	return t, nil
}

func (r *Repository) Remove(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.find(id)
	if i < 0 {
		return domain.ErrNotFound
	}
	r.list = slices.Delete(r.list, i, i+1)
	return nil
}

// find returns the place of a template in the list, or -1. Hold mu.
func (r *Repository) find(id string) int {
	return slices.IndexFunc(r.list, func(t domain.Template) bool { return t.ID() == id })
}
