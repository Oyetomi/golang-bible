package pgstore_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
)

func TestOldRows(t *testing.T) {
	// keep writes a row the way an earlier program did, past all the rules of today.
	keep := func(t *testing.T, pool *pgxpool.Pool, currency, status string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), `INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
			VALUES ('M-4', 'P-88', 4250, $1, 'goods_not_received', $2, $3, $4)`, currency, status, opened, opened.AddDate(0, 0, 14)); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("a dispute that chapter 5's program opened in a currency we'd refuse today can be read and answered", func(t *testing.T) {
		pool := today(t)
		keep(t, pool, "usd", "needs_evidence")
		store := pgstore.New(pool)
		d, err := store.Get(t.Context(), staff, "D-1")
		if err != nil || d.Stored().Currency != "usd" || !d.EvidenceDueAt().Equal(opened.AddDate(0, 0, 14)) {
			t.Fatalf("Get returned a dispute in %q, due on %v, and the error %v; want usd, 15 March, and none", d.Stored().Currency, d.EvidenceDueAt(), err)
		}
		d, err = store.Update(t.Context(), staff, "D-1", func(d *disputes.Dispute) error {
			return d.SendEvidence("courier record", opened.AddDate(0, 0, 10)) // 10 days, and it had 14
		})
		if err != nil || d.Status() != disputes.EvidenceSent || d.Stored().Currency != "usd" {
			t.Errorf("sending evidence left the status %q and the currency %q, with the error %v; want evidence_sent, usd and none", d.Status(), d.Stored().Currency, err)
		}
	})
	t.Run("a status from a newer program is an error that says which dispute and which word, and nobody changes that dispute", func(t *testing.T) {
		pool := today(t)
		// This is what a newer program would do first: teach the table its word.
		if _, err := pool.Exec(t.Context(), `ALTER TABLE disputes DROP CONSTRAINT disputes_status_known`); err != nil {
			t.Fatal(err)
		}
		keep(t, pool, "USD", "expired")
		store := pgstore.New(pool)
		_, read := store.Get(t.Context(), staff, "D-1")
		_, changed := store.Update(t.Context(), staff, "D-1", func(d *disputes.Dispute) error {
			t.Error("Update handed out a dispute whose status this program doesn't know")
			return d.Accept(time.Now())
		})
		for what, err := range map[string]error{"Get": read, "Update": changed} {
			if err == nil || !strings.Contains(err.Error(), "D-1") || !strings.Contains(err.Error(), "expired") || disputes.KindOf(err) != disputes.KindBroken {
				t.Errorf("%s returned the error %v; want one of our own trouble that names D-1 and expired", what, err)
			}
		}
	})
}
