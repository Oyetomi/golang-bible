package notify

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
)

// Remind writes to the merchant of a dispute that nobody has answered yet.
func (l *Letters) Remind(ctx context.Context, pool *pgxpool.Pool, id disputes.ID) error {
	var r Round
	if err := pool.QueryRow(ctx, `SELECT id, merchant_id, reason, evidence_due_at FROM disputes WHERE id = $1 AND status = 'needs_evidence'`, id).
		Scan(&r.Dispute, &r.Merchant, &r.Reason, &r.AnswerBy); err != nil {
		return err
	}
	return l.RoundOpened(ctx, r)
}
