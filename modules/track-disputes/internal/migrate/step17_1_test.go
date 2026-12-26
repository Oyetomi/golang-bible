package migrate_test

import (
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"meridian/internal/migrate"
	"meridian/internal/pgtest"
)

func TestRun(t *testing.T) {
	file := func(sql string) fstest.MapFS { return fstest.MapFS{"0001_first.sql": {Data: []byte(sql)}} }
	t.Run("two packages can each have a file 0001, and each of the two runs once", func(t *testing.T) {
		pool := pgtest.Pool(t)
		var wg sync.WaitGroup
		for range 4 {
			for owner, files := range map[string]fstest.MapFS{"a": file(`CREATE TABLE a (n int)`), "b": file(`CREATE TABLE b (n int)`)} {
				wg.Go(func() {
					if err := migrate.Run(t.Context(), pool, owner, files); err != nil {
						t.Errorf("Run for the package %s returned the error %v; want none", owner, err)
					}
				})
			}
		}
		wg.Wait()
		var names string
		if err := pool.QueryRow(t.Context(), `SELECT string_agg(name, ', ' ORDER BY name) FROM schema_migrations`).Scan(&names); err != nil {
			t.Fatal(err)
		}
		if want := "a/0001_first.sql, b/0001_first.sql"; names != want {
			t.Errorf("schema_migrations names %s; want %s", names, want)
		}
	})
	t.Run("when a file fails, the error names it and nothing of it stays", func(t *testing.T) {
		pool := pgtest.Pool(t)
		err := migrate.Run(t.Context(), pool, "a", file(`CREATE TABLE a (n int); INSERT INTO no_such_table VALUES (1)`))
		if err == nil || !strings.Contains(err.Error(), "a/0001_first.sql") {
			t.Errorf("the file has a mistake, and Run returned the error %v; want one that names a/0001_first.sql", err)
		}
		if err := migrate.Run(t.Context(), pool, "a", file(`CREATE TABLE a (n int)`)); err != nil {
			t.Errorf("with the corrected file, Run returned the error %v; want none", err)
		}
	})
}
