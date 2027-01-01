package board

import "context"

// StatusChanged notes the status of a dispute, in one edition of the board, unless a newer
// one is there already. It may be the first that we hear of this dispute.
func (b *Board) StatusChanged(ctx context.Context, edition int, s Status) error {
	_, err := b.pool.Exec(ctx, `
		INSERT INTO board (edition, dispute, status, status_at, version)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (edition, dispute) DO UPDATE
		SET status = EXCLUDED.status, status_at = EXCLUDED.status_at, version = EXCLUDED.version
		WHERE board.version < EXCLUDED.version`,
		edition, s.Dispute, s.Name, s.At, s.Version)
	return err
}

// MoneyMoved notes what is held and what was given early. The ledger has its own count,
// so the version of the dispute says nothing about it.
func (b *Board) MoneyMoved(ctx context.Context, edition int, m Money) error {
	_, err := b.pool.Exec(ctx, `
		INSERT INTO board (edition, dispute, held_cents, early_cents, entry)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (edition, dispute) DO UPDATE
		SET held_cents = EXCLUDED.held_cents, early_cents = EXCLUDED.early_cents, entry = EXCLUDED.entry
		WHERE board.entry < EXCLUDED.entry`,
		edition, m.Dispute, m.HeldCents, m.EarlyCents, m.Entry)
	return err
}

// PassedOn notes that the card network has the evidence for a round.
func (b *Board) PassedOn(ctx context.Context, edition int, dispute string, round int) error {
	_, err := b.pool.Exec(ctx, `
		INSERT INTO board (edition, dispute, passed_on_round)
		VALUES ($1, $2, $3)
		ON CONFLICT (edition, dispute) DO UPDATE
		SET passed_on_round = EXCLUDED.passed_on_round
		WHERE board.passed_on_round < EXCLUDED.passed_on_round`,
		edition, dispute, round)
	return err
}
