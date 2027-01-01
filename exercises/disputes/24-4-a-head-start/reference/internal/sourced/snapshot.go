package sourced

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// snapshotAfter is how many events Load reads before it saves a snapshot.
const snapshotAfter = 100

// snapshotForm is the number of today's Dispute and today's Apply. Raise it with
// every change of either of them. A snapshot is the answer of old code, and only
// this number says so.
const snapshotForm = 1

// snapshotData is the shape of a snapshot in the table.
type snapshotData struct {
	MerchantID    string    `json:"merchant_id"`
	PaymentID     string    `json:"payment_id"`
	AmountCents   int64     `json:"amount_cents"`
	Currency      string    `json:"currency"`
	Reason        string    `json:"reason"`
	Status        Status    `json:"status"`
	Round         int       `json:"round"`
	EvidenceDueAt time.Time `json:"evidence_due_at"`
	Evidence      string    `json:"evidence"`
	Credited      int64     `json:"credited_cents"`
}

// snapshot returns the saved state of a dispute, or the zero Dispute when there is
// none that this code can use.
func (s *Store) snapshot(ctx context.Context, id disputes.ID) (Dispute, error) {
	var version int
	var data []byte
	err := s.pool.QueryRow(ctx, `
		SELECT version, state FROM dispute_snapshots WHERE dispute_id = $1 AND form = $2`,
		id, snapshotForm).Scan(&version, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return Dispute{}, nil
	}
	if err != nil {
		return Dispute{}, fmt.Errorf("the snapshot of %s: %w", id, err)
	}
	var v snapshotData
	if err := json.Unmarshal(data, &v); err != nil {
		return Dispute{}, fmt.Errorf("the snapshot of %s: %w", id, err)
	}
	amount, err := money.New(v.AmountCents, v.Currency)
	return Dispute{
		version, disputes.MerchantID(v.MerchantID), disputes.PaymentID(v.PaymentID), amount, v.Reason,
		v.Status, v.Round, v.EvidenceDueAt, v.Evidence, v.Credited,
	}, err
}

// saveSnapshot keeps d, unless there's a newer one. Two programs of different
// versions can run side by side for a while, so the higher form wins.
func (s *Store) saveSnapshot(ctx context.Context, id disputes.ID, d Dispute) error {
	data, err := json.Marshal(snapshotData{
		string(d.Merchant), string(d.Payment), d.Amount.Minor(), d.Amount.Currency(), d.Reason,
		d.Status, d.Round, d.EvidenceDueAt, d.Evidence, d.Credited,
	})
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO dispute_snapshots AS old (dispute_id, version, form, state)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (dispute_id) DO UPDATE
		SET version = excluded.version, form = excluded.form, state = excluded.state
		WHERE (old.form, old.version) < (excluded.form, excluded.version)`,
		id, d.Version, snapshotForm, data)
	return err
}
