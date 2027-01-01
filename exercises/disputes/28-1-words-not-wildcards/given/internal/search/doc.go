// Package search finds disputes by words, filters, sort order and archive state.
// It keeps its own denormalized table and imports no other business part.
package search

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Caller says who is asking. Staff sees every merchant; a merchant sees only its own.
// The zero value sees nothing.
type Caller struct {
	MerchantID string
	Staff      bool
}

func (c Caller) valid() bool { return c.Staff || c.MerchantID != "" }

// Document is one dispute's searchable copy.
type Document struct {
	ID          string
	MerchantID  string
	PaymentID   string
	Status      string
	Reason      string
	Summary     string
	Evidence    string
	AmountMinor int64
	Currency    string
	OpenedAt    time.Time
	ArchivedAt  time.Time // zero while live
}

// Hit is one search match together with its relevance rank.
type Hit struct {
	Doc   Document
	Rank  float64
	Fuzzy bool // true when matched via trigram typo fallback
}

// Store owns the search_disputes table and every query against it.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a search store backed by pool. Call Migrate before using it.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Upsert inserts or updates one searchable dispute copy.
func (s *Store) Upsert(ctx context.Context, d Document) error {
	var archived *time.Time
	if !d.ArchivedAt.IsZero() {
		t := whole(d.ArchivedAt)
		archived = &t
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO search_disputes (
			id, merchant_id, payment_id, status, reason, summary, evidence,
			amount_minor, currency, opened_at, archived_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (id) DO UPDATE SET
			merchant_id  = EXCLUDED.merchant_id,
			payment_id   = EXCLUDED.payment_id,
			status       = EXCLUDED.status,
			reason       = EXCLUDED.reason,
			summary      = EXCLUDED.summary,
			evidence     = EXCLUDED.evidence,
			amount_minor = EXCLUDED.amount_minor,
			currency     = EXCLUDED.currency,
			opened_at    = EXCLUDED.opened_at,
			archived_at  = EXCLUDED.archived_at`,
		d.ID, d.MerchantID, d.PaymentID, d.Status, d.Reason, d.Summary, d.Evidence,
		d.AmountMinor, d.Currency, whole(d.OpenedAt), archived)
	if err != nil {
		return fmt.Errorf("index dispute %s: %w", d.ID, err)
	}
	return nil
}

const docColumns = `id, merchant_id, payment_id, status, reason, summary, evidence, amount_minor, currency, opened_at, archived_at`

func scanDoc(row pgx.Row) (Document, error) {
	var (
		d        Document
		archived *time.Time
	)
	err := row.Scan(
		&d.ID, &d.MerchantID, &d.PaymentID, &d.Status, &d.Reason, &d.Summary, &d.Evidence,
		&d.AmountMinor, &d.Currency, &d.OpenedAt, &archived,
	)
	if err != nil {
		return Document{}, err
	}
	d.OpenedAt = d.OpenedAt.UTC()
	if archived != nil {
		d.ArchivedAt = archived.UTC()
	}
	return d, nil
}

func scanHit(row pgx.CollectableRow, fuzzy bool) (Hit, error) {
	var (
		h        Hit
		archived *time.Time
	)
	err := row.Scan(
		&h.Doc.ID, &h.Doc.MerchantID, &h.Doc.PaymentID, &h.Doc.Status, &h.Doc.Reason,
		&h.Doc.Summary, &h.Doc.Evidence, &h.Doc.AmountMinor, &h.Doc.Currency,
		&h.Doc.OpenedAt, &archived, &h.Rank,
	)
	if err != nil {
		return Hit{}, err
	}
	h.Doc.OpenedAt = h.Doc.OpenedAt.UTC()
	if archived != nil {
		h.Doc.ArchivedAt = archived.UTC()
	}
	h.Fuzzy = fuzzy
	return h, nil
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}

// whole truncates to PostgreSQL's microsecond precision in UTC.
func whole(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }
