package statements_test

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/statements"
)

const wrongFee = "D-18 was opened by mistake"

func correct(t *testing.T, pool *pgxpool.Pool, m *merchants, number string, now time.Time, cents ...int64) statements.Document {
	t.Helper()
	d, err := statements.Correct(t.Context(), pool, m, number, wrongFee, fees(t, 1900, cents...), now)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestACorrectionIsADocumentOfItsOwn(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	first := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	m.moves("M-4", "Acme Coffee Holding Inc.", "99 New Road")
	got := correct(t, pool, m, first.Number, april.Add(72*time.Hour), 1500)

	if got.Number != "MS-2027-000002" || got.First != first.Number || got.Revision != 2 || got.Reason != wrongFee {
		t.Errorf("the correction is %s of %s, revision %d, because %q", got.Number, got.First, got.Revision, got.Reason)
	}
	if got.Due != amount(t, 1785-4082, "USD") {
		t.Errorf("it asks for %s, want -22.97 USD: 17.85 is right, and 40.82 was charged", got.Due)
	}
	if got.To.LegalName != "Acme Coffee Holding Inc." {
		t.Errorf("it's for %q. It's issued today, so it takes today's name", got.To.LegalName)
	}
	was, err := statements.Find(t.Context(), pool, first.Number)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(was, first) {
		t.Errorf("the statement itself has changed:\n%+v\n%+v", was, first)
	}
}

func TestACorrectionCanBeCorrected(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	first := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	second := correct(t, pool, m, first.Number, april, 1500)
	// It makes no difference which of the numbers somebody has in front of them.
	third := correct(t, pool, m, first.Number, april, 1500, 1500)
	fourth := correct(t, pool, m, second.Number, april, 1930)

	paid := int64(0)
	for i, d := range []statements.Document{first, second, third, fourth} {
		if d.First != first.Number || d.Revision != i+1 {
			t.Errorf("%s is revision %d of %s, want %d of %s", d.Number, d.Revision, d.First, i+1, first.Number)
		}
		paid += d.Due.Minor()
	}
	if want := fourth.Sums.Total.Minor(); paid != want {
		t.Errorf("all four documents together ask for %d cents, and the last one says that %d is right", paid, want)
	}
}

func TestAWholeStatementCanBeTakenBack(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	first := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	back := correct(t, pool, m, first.Number, april, 0)
	if back.Due.Minor() != -first.Due.Minor() || back.Sums.Total.Minor() != 0 {
		t.Errorf("the total is %s and we ask for %s, want 0.00 USD and %d cents: everything back", back.Sums.Total, back.Due, -first.Due.Minor())
	}
}

func TestCorrectingTwiceChangesNothing(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	first := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	once := correct(t, pool, m, first.Number, april, 1500)
	if twice := correct(t, pool, m, first.Number, april, 1500); !reflect.DeepEqual(once, twice) {
		t.Errorf("the same correction again gives %s for %s, want %s", twice.Number, twice.Due, once.Number)
	}
	const people = 6
	docs, errs := make([]statements.Document, people), make([]error, people)
	var wg sync.WaitGroup
	for i := range people {
		wg.Go(func() {
			docs[i], errs[i] = statements.Correct(t.Context(), pool, m, first.Number, wrongFee, fees(t, 1900, 1930), april)
		})
	}
	wg.Wait()
	for i := range people {
		if errs[i] != nil || docs[i].Number != "MS-2027-000003" {
			t.Errorf("person %d got %q, %v; want MS-2027-000003 for all six. Two corrections of the same thing charge twice", i+1, docs[i].Number, errs[i])
		}
	}
}

func TestWhatACorrectionNeeds(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	first := issue(t, pool, m, march(t, "M-4", 1500), april)
	if _, err := statements.Correct(t.Context(), pool, m, first.Number, "  ", fees(t, 1900, 900), april); !errors.Is(err, statements.ErrNoReason) {
		t.Errorf("without a reason: %v, want ErrNoReason", err)
	}
	if _, err := statements.Correct(t.Context(), pool, m, "MS-2027-000099", wrongFee, fees(t, 1900, 900), april); !errors.Is(err, statements.ErrNotFound) {
		t.Errorf("a statement that isn't there: %v, want ErrNotFound", err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE statement_documents SET total_minor = 0`); err == nil || !strings.Contains(err.Error(), "never changes") {
		t.Errorf("somebody at the database could change what was issued: %v", err)
	}
}
