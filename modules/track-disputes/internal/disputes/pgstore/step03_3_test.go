package pgstore_test

import (
	"errors"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

// These tests don't need sqlc. They send the SQL in queries.sql to a real
// Postgres, which knows best whether it's right.
func TestQueries(t *testing.T) {
	d17 := row{
		"merchant_id": "M-4", "payment_id": "P-88", "amount_cents": int64(4250), "currency": "USD", "reason": "goods_not_received",
		"status": "needs_evidence", "opened_at": opened, "evidence_due_at": opened.AddDate(0, 0, 7), "evidence": nil, "closed_at": nil,
		"case_opened_at": opened.Add(-time.Hour), "rules_from": day(2026, time.January, 1), "answer_by": opened.AddDate(0, 0, 24),
		"second_opened_at": nil, "first_due_at": nil, "first_evidence": nil, "first_closed_at": nil, "case_ref": nil,
	}
	other := maps.Clone(d17)
	other["payment_id"] = "P-89"

	t.Run("the four queries are there, and only GetDispute can return more than one row", func(t *testing.T) {
		for name, want := range map[string]string{"InsertDispute": ":one", "GetDispute": ":many", "LockDispute": ":one", "UpdateDispute": ":one"} {
			if q := query(t, name); q.kind != want {
				t.Errorf("%s has the kind %q; want %s", q.name, q.kind, want)
			}
		}
	})
	t.Run("InsertDispute returns the whole row, with its new id", func(t *testing.T) {
		pool := today(t)
		wantRow(t, "InsertDispute", one(t, pool, "InsertDispute", d17), "D-1", d17)
	})
	t.Run("GetDispute and LockDispute return the whole row of that dispute", func(t *testing.T) {
		pool := today(t)
		one(t, pool, "InsertDispute", d17)
		one(t, pool, "InsertDispute", other)
		for _, name := range []string{"GetDispute", "LockDispute"} {
			wantRow(t, name+" with D-2", one(t, pool, name, asStaff("D-2")), "D-2", other)
			wantRow(t, name+" with D-1", one(t, pool, name, asStaff("D-1")), "D-1", d17)
		}
	})
	t.Run("GetDispute and LockDispute find a dispute for its own merchant and for staff, and for nobody else", func(t *testing.T) {
		pool := today(t)
		one(t, pool, "InsertDispute", d17) // of M-4
		for _, name := range []string{"GetDispute", "LockDispute"} {
			for _, tc := range []struct {
				who   string
				args  row
				finds int
			}{
				{"M-4", row{"id": "D-1", "merchant_id": "M-4", "staff": false}, 1},
				{"staff", asStaff("D-1"), 1},
				{"M-5", row{"id": "D-1", "merchant_id": "M-5", "staff": false}, 0},
				{"a caller whose merchant and staff were forgotten", row{"id": "D-1", "merchant_id": "", "staff": false}, 0},
			} {
				q := query(t, name)
				q.check(t, tc.args)
				rows, _ := pool.Query(t.Context(), q.sql, tc.args)
				found, err := pgx.CollectRows(rows, pgx.RowToMap)
				if err != nil {
					complain(t, q, err)
				}
				if len(found) != tc.finds {
					t.Errorf("%s for %s finds %d rows; want %d", name, tc.who, len(found), tc.finds)
				}
			}
		}
	})
	t.Run("UpdateDispute changes every column of that dispute, counts, and touches no other", func(t *testing.T) {
		pool := today(t)
		one(t, pool, "InsertDispute", d17)
		one(t, pool, "InsertDispute", other)
		changed := row{
			"merchant_id": "M-5", "payment_id": "P-90", "amount_cents": int64(100), "currency": "EUR", "reason": "charged_twice",
			"status": "accepted", "opened_at": opened.Add(time.Hour), "evidence_due_at": opened.AddDate(0, 0, 8), "evidence": nil,
			"closed_at":      opened.AddDate(0, 0, 4),
			"case_opened_at": opened.Add(-2 * time.Hour), "rules_from": day(2027, time.April, 1), "answer_by": opened.AddDate(0, 0, 20),
			"second_opened_at": opened.AddDate(0, 0, 3), "first_due_at": opened.AddDate(0, 0, 1), "first_evidence": "courier record", "first_closed_at": opened.AddDate(0, 0, 2),
			"case_ref": "88-1042",
		}
		args := maps.Clone(changed)
		args["id"] = "D-1"
		got := one(t, pool, "UpdateDispute", args)
		changed["version"] = int64(2)
		wantRow(t, "UpdateDispute with D-1", got, "D-1", changed)
		wantRow(t, "after UpdateDispute with D-1, the row D-1", read(t, pool, "D-1"), "D-1", changed)
		wantRow(t, "after UpdateDispute with D-1, the row D-2", read(t, pool, "D-2"), "D-2", other)
	})
}

// today returns an empty database with the tables as they are now.
func today(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := pgstore.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// day returns what Postgres sends for a column with a date.
func day(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func asStaff(id string) row { return row{"id": id, "merchant_id": "", "staff": true} }

// A named is one query from queries.sql.
type named struct{ name, kind, sql string }

var (
	heading = regexp.MustCompile(`(?m)^-- name: (\w+) (:\w+)[ \t]*$`)
	comment = regexp.MustCompile(`(?m)--.*$`)
)

// query finds one query by its name, the way sqlc does.
func query(t *testing.T, name string) named {
	t.Helper()
	data, err := os.ReadFile("queries.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	at := heading.FindAllStringSubmatchIndex(text, -1)
	for i, m := range at {
		if text[m[2]:m[3]] != name {
			continue
		}
		end := len(text)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		sql := strings.TrimSpace(comment.ReplaceAllString(text[m[1]:end], ""))
		sql = strings.ReplaceAll(sql, "sqlc.embed(disputes)", "disputes.*") // sqlc does that too
		if sql == "" {
			t.Fatalf("%s has no SQL yet", name)
		}
		return named{name, text[m[4]:m[5]], sql}
	}
	t.Fatalf("queries.sql has no query with the heading \"-- name: %s\"", name)
	return named{}
}

var parameter = regexp.MustCompile(`[@$](\w+)`)

// check makes sure that a query's parameters are names of columns.
func (q named) check(t *testing.T, args row) {
	t.Helper()
	for _, m := range parameter.FindAllStringSubmatch(q.sql, -1) {
		if m[0][0] == '$' {
			t.Fatalf("%s has the parameter %s; give it the name of its column, such as @id", q.name, m[0])
		}
		if _, known := args[m[1]]; !known {
			t.Fatalf("%s has the parameter %s, and it's called with %q", q.name, m[0], slices.Sorted(maps.Keys(args)))
		}
	}
}

// complain says why a query didn't run.
func complain(t *testing.T, q named, err error) {
	t.Helper()
	pg, ok := errors.AsType[*pgconn.PgError](err)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		t.Fatalf("%s returned no row; want one", q.name)
	case errors.Is(err, pgx.ErrTooManyRows):
		t.Fatalf("%s returned more than one row", q.name)
	case !ok:
		t.Fatalf("%s doesn't run: %v", q.name, err)
	case pg.Hint != "":
		t.Fatalf("Postgres refuses %s: %s (%s)", q.name, pg.Message, pg.Hint)
	}
	t.Fatalf("Postgres refuses %s: %s", q.name, pg.Message)
}

// one runs a query and returns its only row, by column.
func one(t *testing.T, pool *pgxpool.Pool, name string, args row) map[string]any {
	t.Helper()
	q := query(t, name)
	q.check(t, args)
	rows, _ := pool.Query(t.Context(), q.sql, args)
	got, err := pgx.CollectExactlyOneRow(rows, pgx.RowToMap)
	if err != nil {
		complain(t, q, err)
	}
	return got
}

// read is the test's own way to a row, so that a mistake in GetDispute doesn't
// look like one in UpdateDispute.
func read(t *testing.T, pool *pgxpool.Pool, id string) map[string]any {
	t.Helper()
	rows, _ := pool.Query(t.Context(), `SELECT * FROM disputes WHERE id = $1`, id)
	got, err := pgx.CollectExactlyOneRow(rows, pgx.RowToMap)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func wantRow(t *testing.T, what string, got map[string]any, id string, want row) {
	t.Helper()
	want = maps.Clone(want)
	want["id"] = id
	var missing []string
	for _, column := range slices.Sorted(maps.Keys(want)) {
		value, there := got[column]
		if !there {
			missing = append(missing, column)
			continue
		}
		if at, ok := value.(time.Time); ok {
			value = at.UTC()
		}
		if value != want[column] {
			t.Errorf("%s has %s = %v; want %v", what, column, value, want[column])
		}
	}
	if len(missing) > 0 {
		t.Errorf("%s comes without the columns %q", what, missing)
	}
}
