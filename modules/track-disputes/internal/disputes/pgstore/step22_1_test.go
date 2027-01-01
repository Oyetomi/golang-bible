package pgstore

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
)

func TestExpiredMigration(t *testing.T) {
	const expire = `UPDATE disputes SET status = 'expired', closed_at = '2027-04-28 09:00Z' WHERE id = 'D-1'`

	t.Run("the table takes a dispute that has expired", func(t *testing.T) {
		pool := lived(t)
		if _, err := pool.Exec(t.Context(), expire); err != nil {
			t.Errorf("nobody has answered in D-1, and the table doesn't let it expire: %v", err)
		}
	})
	t.Run("an expired dispute has an end, and no evidence", func(t *testing.T) {
		pool := lived(t)
		if _, err := pool.Exec(t.Context(), expire); err != nil {
			t.Fatalf("D-1 can't expire: %v", err)
		}
		refused(t, pool, "an expired dispute without the time when it ended", `UPDATE disputes SET closed_at = NULL WHERE id = 'D-1'`)
		refused(t, pool, "an expired dispute with evidence", `UPDATE disputes SET evidence = 'courier record' WHERE id = 'D-1'`)
	})
	t.Run("the rules for the other states are as strict as before", func(t *testing.T) {
		pool := lived(t)
		refused(t, pool, "a status that nobody knows", `UPDATE disputes SET status = 'paused' WHERE id = 'D-1'`)
		refused(t, pool, "an open dispute with an end", `UPDATE disputes SET closed_at = now() WHERE id = 'D-1'`)
		refused(t, pool, "an accepted dispute without an end", `UPDATE disputes SET status = 'accepted' WHERE id = 'D-1'`)
		refused(t, pool, "a lost dispute without evidence", `UPDATE disputes SET status = 'lost', closed_at = now() WHERE id = 'D-1'`)
	})
	t.Run("nobody waits while the old rows are checked, and at the end all of them have been", func(t *testing.T) {
		names, err := fs.Glob(migrations, "migrations/*.sql")
		if err != nil {
			t.Fatal(err)
		}
		from := slices.IndexFunc(names, func(name string) bool { return name >= "migrations/0014" })
		if from < 0 {
			t.Fatal("there's no migration 0014")
		}
		pool := pgtest.Pool(t)
		if err := migrate(t.Context(), pool, only(t, names[:from])); err != nil {
			t.Fatal(err)
		}
		if err := migrate(t.Context(), pool, only(t, names[:from+1])); err != nil {
			t.Fatal(err)
		}
		checked := unchecked(t, pool)
		if len(checked) == 0 {
			t.Errorf("%s reads every old row while it holds the table, and until that's done nobody can use it; add the rules with NOT VALID", names[from])
		}
		if err := migrate(t.Context(), pool, only(t, names)); err != nil {
			t.Fatal(err)
		}
		if left := unchecked(t, pool); len(left) > 0 {
			t.Errorf("after all files, %q still haven't seen the old rows; want a VALIDATE CONSTRAINT for each of them in 0015", left)
		}
	})
}

// unchecked returns the rules of the table that haven't seen the old rows yet.
func unchecked(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, _ := pool.Query(t.Context(), `SELECT conname::text FROM pg_constraint
		WHERE conrelid = 'disputes'::regclass AND contype = 'c' AND NOT convalidated ORDER BY 1`)
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}
