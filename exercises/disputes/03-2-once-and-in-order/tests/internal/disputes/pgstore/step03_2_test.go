package pgstore

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
)

func TestMigrate(t *testing.T) {
	t.Run("a second start works, and the disputes are still there", func(t *testing.T) {
		pool, ctx := pgtest.Pool(t), limit(t)
		if err := Migrate(ctx, pool); err != nil {
			t.Fatalf("the first Migrate returned the error %v; want none", err)
		}
		_, err := pool.Exec(ctx, `INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
			VALUES ('M-4', 'P-88', 4250, 'USD', 'goods_not_received', 'needs_evidence', now(), now() + interval '7 days')`)
		if err != nil {
			t.Fatal(err)
		}
		if err := Migrate(ctx, pool); err != nil {
			t.Fatalf("the second Migrate returned the error %v; want none", err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM disputes`).Scan(&n); n != 1 || err != nil {
			t.Errorf("after the second start there are %d disputes, and the error is %v; want 1 and none", n, err)
		}
	})
	t.Run("a new file runs at the next start, and the old ones don't run again", func(t *testing.T) {
		pool, ctx := pgtest.Pool(t), limit(t)
		files := version("0001_first", "0002_second")
		if err := migrate(ctx, pool, files); err != nil {
			t.Fatalf("migrate returned the error %v; want none", err)
		}
		files = version("0001_first", "0002_second", "0003_third")
		if err := migrate(ctx, pool, files); err != nil {
			t.Fatalf("with a new file, migrate returned the error %v; want none", err)
		}
		wantRuns(t, pool, "0001_first", "0002_second", "0003_third")
	})
	t.Run("when a file fails, nothing of it stays, and the next start runs it again", func(t *testing.T) {
		pool, ctx := pgtest.Pool(t), limit(t)
		files := version("0001_first", "0002_second")
		good := files["0002_second.sql"]
		files["0002_second.sql"] = &fstest.MapFile{Data: append(slices.Clone(good.Data), "; INSERT INTO no_such_table VALUES (1)"...)}
		if err := migrate(ctx, pool, files); err == nil || !strings.Contains(err.Error(), "0002_second") {
			t.Errorf("0002_second.sql has a mistake, and migrate returned the error %v; want one that names the file", err)
		}
		wantRuns(t, pool, "0001_first")
		files["0002_second.sql"] = good // somebody corrected it
		if err := migrate(ctx, pool, files); err != nil {
			t.Fatalf("with the corrected file, migrate returned the error %v; want none", err)
		}
		wantRuns(t, pool, "0001_first", "0002_second")
	})
	t.Run("eight programs that start at the same moment all work, and each file runs once", func(t *testing.T) {
		address, ctx := pgtest.URL(t), limit(t)
		files := version("0001_first", "0002_second")
		start := make(chan struct{})
		var wg sync.WaitGroup
		for n := range 8 {
			pool := connect(t, address)
			if err := pool.Ping(ctx); err != nil { // so that nobody loses time with connecting
				t.Fatal(err)
			}
			wg.Go(func() {
				<-start
				if err := migrate(ctx, pool, files); err != nil {
					t.Errorf("in program %d, migrate returned the error %v; want none", n+1, err)
				}
			})
		}
		close(start)
		wg.Wait()
		wantRuns(t, connect(t, address), "0001_first", "0002_second")
	})
}

// version returns the files of a program. Each one writes its name in the table
// runs, and the first one makes that table.
func version(names ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for i, name := range names {
		sql := "INSERT INTO runs (file) VALUES ('" + name + "')"
		if i == 0 {
			sql = "CREATE TABLE runs (n serial, file text); " + sql
		}
		files[name+".sql"] = &fstest.MapFile{Data: []byte(sql)}
	}
	return files
}

func wantRuns(t *testing.T, pool *pgxpool.Pool, want ...string) {
	t.Helper()
	rows, _ := pool.Query(t.Context(), `SELECT file FROM runs ORDER BY n`)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Errorf("reading what ran: %v", err)
	} else if !slices.Equal(got, want) {
		t.Errorf("these files ran, in this order: %q; want %q", got, want)
	}
}

// limit ends whatever hangs, such as two transactions that wait for each other.
func limit(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// connect opens a pool of its own, as each program has one.
func connect(t *testing.T, address string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
