package statements_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/statements"
)

// april is when March's statements are issued.
var april = time.Date(2027, time.April, 1, 6, 0, 0, 0, time.UTC)

// merchants is the list of merchants as it is today. A test can change it.
type merchants struct {
	mu   sync.Mutex
	list map[string]statements.Party
}

func newMerchants() *merchants {
	return &merchants{list: map[string]statements.Party{
		"M-4": {LegalName: "Acme Coffee Roasters LLC", Address: []string{"12 Mill Lane", "Portland, OR 97201"}},
		"M-9": {LegalName: "Harbour Hotels Inc.", Address: []string{"1 Quay Street", "Boston, MA 02110"}},
	}}
}

func (m *merchants) Party(_ context.Context, id string) (statements.Party, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, known := m.list[id]
	if !known {
		return p, errors.New("no such merchant")
	}
	return p, nil
}

func (m *merchants) moves(id, name string, address ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list[id] = statements.Party{LegalName: name, Address: address}
}

func march(t testing.TB, merchant string, cents ...int64) statements.Draft {
	return statements.Draft{Merchant: merchant, Month: "2027-03", Lines: fees(t, 1900, cents...)}
}

func issue(t *testing.T, pool *pgxpool.Pool, m *merchants, d statements.Draft, now time.Time) statements.Document {
	t.Helper()
	doc, err := statements.Issue(t.Context(), pool, m, d, now)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestAStatementIsIssued(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	got := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	if got.Number != "MS-2027-000001" || got.First != got.Number || got.Revision != 1 {
		t.Errorf("the first document is %s, of %s, revision %d; want MS-2027-000001 twice, and 1", got.Number, got.First, got.Revision)
	}
	if want := m.list["M-4"]; !reflect.DeepEqual(got.To, want) {
		t.Errorf("it's for %q, want the legal name and the address: %q", got.To, want)
	}
	if got.Due != amount(t, 3430+652, "USD") {
		t.Errorf("Acme owes %s, want 40.82 USD", got.Due)
	}
	read, err := statements.Find(t.Context(), pool, got.Number)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read, got) {
		t.Errorf("Find returns another document than Issue did:\n%+v\n%+v", read, got)
	}
	if _, err := statements.Find(t.Context(), pool, "MS-2027-000999"); !errors.Is(err, statements.ErrNotFound) {
		t.Errorf("a number that nobody has: %v, want ErrNotFound", err)
	}
}

func TestTheMerchantMovesAndTheDocumentStays(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	before := issue(t, pool, m, march(t, "M-4", 1500), april)
	m.moves("M-4", "Acme Coffee Holding Inc.", "99 New Road", "Seattle, WA 98101")
	read, err := statements.Find(t.Context(), pool, before.Number)
	if err != nil {
		t.Fatal(err)
	}
	if read.To.LegalName != "Acme Coffee Roasters LLC" || len(read.To.Address) != 2 || read.To.Address[0] != "12 Mill Lane" {
		t.Errorf("after the move, March's statement is for %q. A document shows what was true when it was issued", read.To)
	}
}

func TestAskingTwiceGivesTheSameDocument(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	first := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	m.moves("M-4", "Acme Coffee Holding Inc.", "99 New Road")
	again := issue(t, pool, m, march(t, "M-4", 1500, 1930), april.Add(48*time.Hour))
	if !reflect.DeepEqual(first, again) {
		t.Errorf("the second time gives another document:\n%+v\n%+v", again, first)
	}
	if next := issue(t, pool, m, march(t, "M-9", 900), april); next.Number != "MS-2027-000002" {
		t.Errorf("the next merchant gets %s, want MS-2027-000002: asking twice has used up a number", next.Number)
	}
	was, err := statements.Issue(t.Context(), pool, m, march(t, "M-4", 1500), april)
	if !errors.Is(err, statements.ErrIssued) {
		t.Errorf("the same month with other lines: %v, want ErrIssued", err)
	}
	if was.Number != first.Number {
		t.Errorf("with ErrIssued comes %q, want the document that is there, %s", was.Number, first.Number)
	}
}

func TestAnotherTaxRuleDoesNotTouchOldDocuments(t *testing.T) {
	pool := newTables(t)
	// A statement from a time when the tax was rounded for each line: 11.01, and not 11.00.
	_, err := pool.Exec(t.Context(), `
		INSERT INTO statement_documents (number, first, revision, reason, merchant, month, currency, legal_name, address,
			lines, rates, net_minor, tax_minor, total_minor, due_minor, issued_at)
		VALUES ('MS-2026-000001', 'MS-2026-000001', 1, '', 'M-4', '2026-11', 'USD', 'Acme Coffee Roasters LLC', '{12 Mill Lane}',
			'[{"text": "D-1", "net": 1930, "rate": 1900}, {"text": "D-2", "net": 1930, "rate": 1900}, {"text": "D-3", "net": 1930, "rate": 1900}]',
			'[{"rate": 1900, "net": 5790, "tax": 1101}]', 5790, 1101, 6891, 6891, '2026-12-01T06:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	old, err := statements.Find(t.Context(), pool, "MS-2026-000001")
	if err != nil {
		t.Fatal(err)
	}
	if old.Sums.Tax != amount(t, 1101, "USD") || old.Due != amount(t, 6891, "USD") {
		t.Errorf("an old statement now says tax %s and total %s, want 11.01 and 68.91, as on the day of issue", old.Sums.Tax, old.Due)
	}
}

func TestAMerchantThatNobodyKnows(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	if d, err := statements.Issue(t.Context(), pool, m, march(t, "M-77", 1500), april); err == nil {
		t.Errorf("issued %s to %q, a merchant without a legal name", d.Number, d.To)
	}
	if d := issue(t, pool, m, march(t, "M-4", 1500), april); d.Number != "MS-2027-000001" {
		t.Errorf("the first statement has the number %s: the failed one has used one up", d.Number)
	}
}

func TestTwoProgramsIssueTheSameMonth(t *testing.T) {
	pool, m := newTables(t), newMerchants()
	const programs = 8
	docs, errs := make([]statements.Document, programs), make([]error, programs)
	var wg sync.WaitGroup
	for i := range programs {
		wg.Go(func() { docs[i], errs[i] = statements.Issue(t.Context(), pool, m, march(t, "M-4", 1500), april) })
	}
	wg.Wait()
	for i := range programs {
		if errs[i] != nil || docs[i].Number != "MS-2027-000001" {
			t.Errorf("program %d got %q, %v; want MS-2027-000001, like everybody else", i+1, docs[i].Number, errs[i])
		}
	}
	if next := issue(t, pool, m, march(t, "M-9", 900), april); next.Number != "MS-2027-000002" {
		t.Errorf("the next document is %s, want MS-2027-000002: whoever came second has used up a number", next.Number)
	}
}
