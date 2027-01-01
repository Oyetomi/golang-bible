package board

import "context"

// StatusChanged notes the status of a dispute, in one edition of the board.
//
// TODO: the draft believes that everything comes once and in its order.
func (b *Board) StatusChanged(ctx context.Context, edition int, s Status) error {
	_, err := b.pool.Exec(ctx, `
		UPDATE board SET status = $3, status_at = $4, version = $5
		WHERE edition = $1 AND dispute = $2`,
		edition, s.Dispute, s.Name, s.At, s.Version)
	return err
}

// MoneyMoved notes what is held and what was given early.
//
// TODO: so does this one.
func (b *Board) MoneyMoved(ctx context.Context, edition int, m Money) error {
	_, err := b.pool.Exec(ctx, `
		UPDATE board SET held_cents = $3, early_cents = $4, entry = $5
		WHERE edition = $1 AND dispute = $2`,
		edition, m.Dispute, m.HeldCents, m.EarlyCents, m.Entry)
	return err
}

// PassedOn notes that the card network has the evidence for a round.
//
// TODO: and this one.
func (b *Board) PassedOn(ctx context.Context, edition int, dispute string, round int) error {
	_, err := b.pool.Exec(ctx, `
		UPDATE board SET passed_on_round = $3
		WHERE edition = $1 AND dispute = $2`,
		edition, dispute, round)
	return err
}
