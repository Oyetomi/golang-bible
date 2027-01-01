package statements_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
	"meridian/internal/statements"
)

func newTables(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := statements.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

var errChanged = errors.New("changed our mind")

// take runs a transaction that takes one number, and ends it with end.
func take(ctx context.Context, pool *pgxpool.Pool, series string, end error) (number string, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		number, err = statements.Next(ctx, tx, series)
		if err != nil {
			return err
		}
		return end
	})
	return number, err
}

func TestNumbersFollowEachOther(t *testing.T) {
	pool := newTables(t)
	for i := 1; i <= 3; i++ {
		got, err := take(t.Context(), pool, "MS-2027", nil)
		if want := fmt.Sprintf("MS-2027-%06d", i); err != nil || got != want {
			t.Fatalf("number %d is %q, %v; want %s", i, got, err, want)
		}
	}
	if got, err := take(t.Context(), pool, "MS-2028", nil); err != nil || got != "MS-2028-000001" {
		t.Errorf("the first number of a new year is %q, %v; want MS-2028-000001", got, err)
	}
}

func TestANumberThatWasNotUsedComesBack(t *testing.T) {
	pool := newTables(t)
	if _, err := take(t.Context(), pool, "MS-2027", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := take(t.Context(), pool, "MS-2027", errChanged); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	got, err := take(t.Context(), pool, "MS-2027", nil)
	if err != nil || got != "MS-2027-000002" {
		t.Errorf("after a transaction that was rolled back comes %q, %v; want MS-2027-000002. A number that nobody can explain is missing", got, err)
	}
}

func TestACrowdGetsEveryNumberOnce(t *testing.T) {
	pool := newTables(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	const people, each = 8, 15
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		kept []string
	)
	for p := range people {
		wg.Go(func() {
			for i := range each {
				var end error
				if (p+i)%5 == 0 {
					end = errChanged
				}
				number, err := take(ctx, pool, "MS-2027", end)
				if errors.Is(err, errChanged) {
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				kept = append(kept, number)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	slices.Sort(kept)
	for i, number := range kept {
		if want := fmt.Sprintf("MS-2027-%06d", i+1); number != want {
			t.Fatalf("place %d of %d has the number %s, want %s: two statements have the same number, or one is missing", i+1, len(kept), number, want)
		}
	}
}
