// Package app holds the use cases: what people can do with templates.
package app

import (
	"context"

	"measure/layered/domain"
)

// A Service runs the use cases against a repository.
type Service struct{ repo domain.Repository }

// NewService returns a service that keeps its templates in repo.
func NewService(repo domain.Repository) *Service { return &Service{repo: repo} }

// Create adds a template.
func (s *Service) Create(ctx context.Context, in domain.Details) (domain.Template, error) {
	t, err := domain.New(in)
	if err != nil {
		return domain.Template{}, err
	}
	return s.repo.Add(ctx, t)
}

// Get returns one template.
func (s *Service) Get(ctx context.Context, id string) (domain.Template, error) {
	return s.repo.Get(ctx, id)
}

// List returns every template.
func (s *Service) List(ctx context.Context) ([]domain.Template, error) {
	return s.repo.List(ctx)
}

// Change replaces what a template says.
func (s *Service) Change(ctx context.Context, id string, in domain.Details) (domain.Template, error) {
	return s.repo.Update(ctx, id, func(t *domain.Template) error { return t.Change(in) })
}

// Remove deletes a template.
func (s *Service) Remove(ctx context.Context, id string) error {
	return s.repo.Remove(ctx, id)
}
