package pgstore_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
)

// A row holds the values of one insert, by column.
type row = pgx.NamedArgs

func TestSchema(t *testing.T) {
	t.Run("a dispute that follows the rules gets in, before and after its evidence", func(t *testing.T) {
		pool := tables(t)
		for _, tc := range []struct {
			id     string
			change row
		}{
			{"D-1", nil},
			{"D-2", row{"status": "evidence_sent", "evidence": "courier record: delivered 20 February"}},
			{"D-3", row{"amount_cents": 1, "merchant_id": "x"}},
		} {
			if id, err := insert(t, pool, tc.change); id != tc.id || err != nil {
				t.Errorf("a good dispute%s got the id %q and the error %v; want %q and none", with(tc.change), id, err, tc.id)
			}
		}
	})
	refused := func(rule string, changes ...row) {
		t.Run(rule, func(t *testing.T) {
			pool := tables(t)
			for _, change := range changes {
				_, err := insert(t, pool, change)
				if pg, ok := errors.AsType[*pgconn.PgError](err); err == nil {
					t.Errorf("the table took a dispute%s; want a refusal", with(change))
				} else if !ok || pg.Code != "23514" && pg.Code != "23502" { // a CHECK, or NOT NULL
					t.Errorf("a dispute%s: the error is %v; want a refusal by a constraint", with(change), err)
				}
			}
		})
	}
	refused("an amount is above zero", row{"amount_cents": 0}, row{"amount_cents": -4250})
	refused("a status is one that the rules know", row{"status": "banana"}, row{"status": ""}, row{"status": "NEEDS_EVIDENCE"})
	refused("evidence is there when the status says that it was sent", row{"status": "evidence_sent", "evidence": nil})
	refused("evidence isn't there while we still wait for it", row{"evidence": "courier record"})
	refused("evidence isn't blank", row{"status": "evidence_sent", "evidence": ""}, row{"status": "evidence_sent", "evidence": "   "})
	refused("merchant, payment, currency and reason aren't blank",
		row{"merchant_id": ""}, row{"merchant_id": "   "}, row{"payment_id": ""}, row{"currency": " "}, row{"reason": ""})
	refused("evidence is due after the dispute opened", row{"evidence_due_at": opened}, row{"evidence_due_at": opened.Add(-time.Hour)})
	refused("nothing but the evidence may be missing",
		row{"merchant_id": nil}, row{"payment_id": nil}, row{"amount_cents": nil}, row{"currency": nil},
		row{"reason": nil}, row{"status": nil}, row{"opened_at": nil}, row{"evidence_due_at": nil})
}

var opened = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

// tables returns an empty database in which the first migration has run.
func tables(t *testing.T) *pgxpool.Pool {
	t.Helper()
	sql, err := os.ReadFile("migrations/0001_disputes.sql")
	if err != nil {
		t.Fatal(err)
	}
	pool := pgtest.Pool(t)
	if _, err := pool.Exec(t.Context(), string(sql)); err != nil {
		t.Fatalf("0001_disputes.sql doesn't run: %v", err)
	}
	return pool
}

// insert tries to add a good dispute with some of its values changed.
func insert(t *testing.T, pool *pgxpool.Pool, change row) (id string, err error) {
	t.Helper()
	values := row{
		"merchant_id": "M-4", "payment_id": "P-88", "amount_cents": 4250, "currency": "USD", "reason": "goods_not_received",
		"status": "needs_evidence", "opened_at": opened, "evidence_due_at": opened.AddDate(0, 0, 7), "evidence": nil,
	}
	maps.Copy(values, change)
	err = pool.QueryRow(t.Context(), `
		INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, evidence)
		VALUES (@merchant_id, @payment_id, @amount_cents, @currency, @reason, @status, @opened_at, @evidence_due_at, @evidence)
		RETURNING id`, values).Scan(&id)
	return id, err
}

// with says what is special about a row: " with amount_cents = 0".
func with(change row) string {
	text := ""
	for _, column := range slices.Sorted(maps.Keys(change)) {
		if text != "" {
			text += " and"
		}
		switch v := change[column].(type) {
		case nil:
			text += fmt.Sprintf(" %s = NULL", column)
		case string:
			text += fmt.Sprintf(" %s = '%s'", column, v)
		case time.Time:
			text += fmt.Sprintf(" %s = %s", column, v.Format(time.DateTime))
		default:
			text += fmt.Sprintf(" %s = %v", column, v)
		}
	}
	if text == "" {
		return ""
	}
	return " with" + text
}
