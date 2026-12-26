package versions_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/versions"
)

// tooEarly asks InTurn about a version that can't be used yet.
func tooEarly(t *testing.T, pool *pgxpool.Pool, about string, version int64, why string) {
	t.Helper()
	use, err := ask(t.Context(), pool, versions.InTurn, "history", about, version)
	if use || !errors.Is(err, versions.ErrEarly) {
		t.Fatalf("version %d of %s: got %v and the error %v, want false and ErrEarly, because %s", version, about, use, err, why)
	}
	if class := messaging.ClassOf(err); class != messaging.ClassTemporary {
		t.Errorf("version %d of %s: the error %q is a %s failure, so the event would be put aside at once; want a temporary one", version, about, err, class)
	}
}

func TestInTurn(t *testing.T) {
	const next = "it comes right after what history knows"
	t.Run("events in the right order are used one after the other", func(t *testing.T) {
		pool := newTable(t)
		for version := int64(1); version <= 4; version++ {
			want(t, pool, versions.InTurn, "history", "D-17", version, true, next)
		}
		want(t, pool, versions.InTurn, "history", "D-22", 1, true, "it's the first of another dispute")
	})
	t.Run("an event that comes too early has to wait until the gap is closed", func(t *testing.T) {
		pool := newTable(t)
		tooEarly(t, pool, "D-17", 2, "version 1 is missing")
		want(t, pool, versions.InTurn, "history", "D-17", 1, true, next)
		tooEarly(t, pool, "D-17", 4, "versions 2 and 3 are missing")
		tooEarly(t, pool, "D-17", 3, "version 2 is missing")
		want(t, pool, versions.InTurn, "history", "D-17", 2, true, next)
		want(t, pool, versions.InTurn, "history", "D-17", 3, true, next)
		want(t, pool, versions.InTurn, "history", "D-17", 4, true, next)
	})
	t.Run("a repeat is dropped, and isn't an error", func(t *testing.T) {
		pool := newTable(t)
		want(t, pool, versions.InTurn, "history", "D-17", 1, true, next)
		want(t, pool, versions.InTurn, "history", "D-17", 1, false, "it was used before")
		want(t, pool, versions.InTurn, "history", "D-17", 2, true, next)
		want(t, pool, versions.InTurn, "history", "D-17", 1, false, "it was used before")
	})
	t.Run("when two copies get the same event at the same moment, one of them uses it", func(t *testing.T) {
		first, second, err := both(t, newTable(t), versions.InTurn, 1, 1)
		if err != nil {
			t.Fatalf("version 1 came to a second copy while the first one worked on it, and the second got the error %v, want none", err)
		}
		if !first || second {
			t.Errorf("version 1 came to two copies at the same moment; they got %v and %v, want true and false", first, second)
		}
	})
	t.Run("a history that waits for the gaps is complete and in order", func(t *testing.T) {
		pool := newTable(t)
		if _, err := pool.Exec(t.Context(), `CREATE TABLE history (line bigint GENERATED ALWAYS AS IDENTITY, version bigint NOT NULL)`); err != nil {
			t.Fatal(err)
		}
		// What failed goes to the end of the queue, as with a broker that brings it again
		// after a pause. Version 3 comes twice.
		queue := []int64{5, 3, 1, 3, 4, 2}
		for turns := 0; len(queue) > 0; turns++ {
			if turns == 100 {
				t.Fatalf("after 100 turns, versions %v still wait", queue)
			}
			version := queue[0]
			queue = queue[1:]
			err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
				use, err := versions.InTurn(t.Context(), tx, "history", "D-17", version)
				if err != nil || !use {
					return err
				}
				_, err = tx.Exec(t.Context(), `INSERT INTO history (version) VALUES ($1)`, version)
				return err
			})
			if errors.Is(err, versions.ErrEarly) {
				queue = append(queue, version)
			} else if err != nil {
				t.Fatal(err)
			}
		}
		rows, err := pool.Query(t.Context(), `SELECT version FROM history ORDER BY line`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			t.Fatal(err)
		}
		if want := []int64{1, 2, 3, 4, 5}; !slices.Equal(got, want) {
			t.Errorf("the events came as 5, 3, 1, 3, 4, 2, and the history is %v, want %v", got, want)
		}
	})
}
