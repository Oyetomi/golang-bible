package sourced

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// follow brings the worklist up to date with one more event. It's Apply for a list:
// most events don't matter to it.
func follow(ctx context.Context, tx pgx.Tx, id disputes.ID, e Event) error {
	var err error
	switch e := e.(type) {
	case DisputeOpened:
		_, err = tx.Exec(ctx, `
			INSERT INTO disputes_waiting (dispute_id, merchant_id, amount_cents, currency, until)
			VALUES ($1, $2, $3, $4, $5)`,
			id, e.Merchant, e.Amount.Minor(), e.Amount.Currency(), e.EvidenceDueAt)
	case SecondRoundOpened:
		_, err = tx.Exec(ctx, `UPDATE disputes_waiting SET until = $2 WHERE dispute_id = $1`, id, e.EvidenceDueAt)
	case EvidenceSent, DisputeAccepted, DisputeExpired:
		_, err = tx.Exec(ctx, `UPDATE disputes_waiting SET until = NULL WHERE dispute_id = $1`, id)
	}
	return err
}

// A Waiting dispute needs evidence from its merchant.
type Waiting struct {
	ID       disputes.ID
	Merchant disputes.MerchantID
	Amount   money.Money
	Until    time.Time
}

// Waiting returns the disputes that wait for evidence, the most urgent first.
func (s *Store) Waiting(ctx context.Context, limit int) ([]Waiting, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT dispute_id, merchant_id, amount_cents, currency, until
		FROM disputes_waiting WHERE until IS NOT NULL
		ORDER BY until, dispute_id LIMIT $1`, limit)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Waiting, error) {
		var w Waiting
		var cents int64
		var currency string
		if err := row.Scan(&w.ID, &w.Merchant, &cents, &currency, &w.Until); err != nil {
			return w, err
		}
		w.Until = w.Until.UTC()
		var err error
		w.Amount, err = money.New(cents, currency)
		return w, err
	})
}

// RebuildWaiting throws the worklist away and makes it again from the events.
// Nobody can add an event while it runs.
func (s *Store) RebuildWaiting(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE dispute_events IN SHARE MODE`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM disputes_waiting`); err != nil {
			return err
		}
		type row struct {
			ID   disputes.ID
			Name string
			Form int
			Data []byte
			At   time.Time
		}
		rows, _ := tx.Query(ctx, `SELECT dispute_id, name, form, data, at FROM dispute_events ORDER BY dispute_id, version`)
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
		if err != nil {
			return err
		}
		for _, r := range all {
			e, err := decode(r.Name, r.Form, r.Data, r.At)
			if err != nil {
				return fmt.Errorf("an event of %s: %w", r.ID, err)
			}
			if err := follow(ctx, tx, r.ID, e); err != nil {
				return err
			}
		}
		return nil
	})
}
