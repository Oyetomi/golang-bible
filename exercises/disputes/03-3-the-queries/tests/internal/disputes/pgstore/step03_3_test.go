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
)

// These tests don't need sqlc. They send the SQL in queries.sql to a real
// Postgres, which knows best whether it's right.
func TestQueries(t *testing.T) {
	d17 := row{
		"merchant_id": "M-4", "payment_id": "P-88", "amount_cents": int64(4250), "currency": "USD", "reason": "goods_not_received",
		"status": "needs_evidence", "opened_at": opened, "evidence_due_at": opened.AddDate(0, 0, 7), "evidence": nil,
	}
	other := maps.Clone(d17)
	other["payment_id"] = "P-89"

	t.Run("the three queries are there, each with its name and its kind", func(t *testing.T) {
		for _, want := range []named{{name: "InsertDispute", kind: ":one"}, {name: "GetDispute", kind: ":one"}, {name: "UpdateDispute", kind: ":execrows"}} {
			if q := query(t, want.name); q.kind != want.kind {
				t.Errorf("%s has the kind %q; want %q", q.name, q.kind, want.kind)
			}
		}
	})
	t.Run("InsertDispute returns the whole row, with its new id", func(t *testing.T) {
		pool := tables(t)
		wantRow(t, "InsertDispute", one(t, pool, "InsertDispute", d17), "D-1", d17)
	})
	t.Run("GetDispute returns the whole row of that dispute", func(t *testing.T) {
		pool := tables(t)
		one(t, pool, "InsertDispute", d17)
		one(t, pool, "InsertDispute", other)
		wantRow(t, "GetDispute with D-2", one(t, pool, "GetDispute", row{"id": "D-2"}), "D-2", other)
		wantRow(t, "GetDispute with D-1", one(t, pool, "GetDispute", row{"id": "D-1"}), "D-1", d17)
	})
	t.Run("UpdateDispute changes every column of that dispute, and touches no other", func(t *testing.T) {
		pool := tables(t)
		one(t, pool, "InsertDispute", d17)
		one(t, pool, "InsertDispute", other)
		changed := row{
			"merchant_id": "M-5", "payment_id": "P-90", "amount_cents": int64(100), "currency": "EUR", "reason": "charged_twice",
			"status": "evidence_sent", "opened_at": opened.Add(time.Hour), "evidence_due_at": opened.AddDate(0, 0, 8), "evidence": "two orders, 1041 and 1042",
		}
		if n := update(t, pool, "D-1", changed); n != 1 {
			t.Errorf("UpdateDispute with D-1 changed %d rows; want 1", n)
		}
		wantRow(t, "after UpdateDispute with D-1, the row D-1", read(t, pool, "D-1"), "D-1", changed)
		wantRow(t, "after UpdateDispute with D-1, the row D-2", read(t, pool, "D-2"), "D-2", other)
	})
	t.Run("UpdateDispute with an id that no dispute has changes nothing", func(t *testing.T) {
		pool := tables(t)
		one(t, pool, "InsertDispute", d17)
		if n := update(t, pool, "D-99", other); n != 0 {
			t.Errorf("UpdateDispute with D-99 changed %d rows; want 0", n)
		}
	})
}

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

func update(t *testing.T, pool *pgxpool.Pool, id string, values row) int64 {
	t.Helper()
	q := query(t, "UpdateDispute")
	args := maps.Clone(values)
	args["id"] = id
	q.check(t, args)
	done, err := pool.Exec(t.Context(), q.sql, args)
	if err != nil {
		complain(t, q, err)
	}
	return done.RowsAffected()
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
