package network

import (
	"context"

	"meridian/internal/disputes"
)

// Hear gives news to the disputes.
func Hear(s *disputes.Service) func(context.Context, News) error {
	return func(ctx context.Context, n News) error {
		if d, ok := n.(Decided); ok {
			outcome := "lost"
			if d.Won {
				outcome = "won"
			}
			_, err := s.RecordOutcome(ctx, disputes.Caller{Staff: true}, disputes.ID(d.Case), outcome)
			return err
		}
		return nil
	}
}
