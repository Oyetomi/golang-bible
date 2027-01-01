package statements_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/files"
	"meridian/internal/statements"
)

// A shelf is a store in memory. A test can break it, and can do something at the moment
// when it's asked for its list.
type shelf struct {
	mu         sync.Mutex
	content    map[string][]byte
	saved      map[string]time.Time
	clock      time.Time // what goes into SavedAt
	afterSave  func() error
	beforeList func()
	afterList  func()
}

func newShelf(clock time.Time) *shelf {
	return &shelf{content: map[string][]byte{}, saved: map[string]time.Time{}, clock: clock}
}

func (s *shelf) Save(_ context.Context, name string, content []byte) error {
	s.mu.Lock()
	s.content[name], s.saved[name] = content, s.clock
	after := s.afterSave
	s.mu.Unlock()
	if after != nil {
		return after()
	}
	return nil
}

func (s *shelf) Open(_ context.Context, name string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.content[name]; ok {
		return c, nil
	}
	return nil, files.ErrNotFound
}

func (s *shelf) List(context.Context) (list []files.File, _ error) {
	if s.beforeList != nil {
		s.beforeList()
	}
	s.mu.Lock()
	for _, name := range slices.Sorted(maps.Keys(s.content)) {
		list = append(list, files.File{Name: name, Size: int64(len(s.content[name])), SavedAt: s.saved[name]})
	}
	s.mu.Unlock()
	if s.afterList != nil {
		s.afterList()
	}
	return list, nil
}

func (s *shelf) Delete(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.content, name)
	return nil
}

func deliver(t *testing.T, pool *pgxpool.Pool, s *shelf, number string) statements.Filing {
	t.Helper()
	f, err := statements.Deliver(t.Context(), pool, s, number, april)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// promised checks that the file of a document can be opened.
func promised(t *testing.T, pool *pgxpool.Pool, s *shelf, number, when string) {
	t.Helper()
	f, err := statements.FileOf(t.Context(), pool, number)
	if err != nil {
		t.Fatalf("%s: %v", when, err)
	}
	if _, err := s.Open(t.Context(), f.File); err != nil {
		t.Errorf("%s, the table says that %s lies in %s, and there is no such file. The merchant's download fails", when, number, f.File)
	}
}

func TestADocumentGetsItsFile(t *testing.T) {
	pool, m, s := newTables(t), newMerchants(), newShelf(april)
	doc := issue(t, pool, m, march(t, "M-4", 1500, 1930), april)
	if left, err := statements.Undelivered(t.Context(), pool); err != nil || !slices.Equal(left, []string{doc.Number}) {
		t.Errorf("before that, %v have no file, %v; want %s", left, err, doc.Number)
	}
	first := deliver(t, pool, s, doc.Number)
	content, err := s.Open(t.Context(), first.File)
	if err != nil || !bytes.HasPrefix(content, []byte("%PDF-")) || !bytes.Contains(content, []byte("Acme Coffee Roasters LLC")) {
		t.Errorf("the file %s isn't a PDF for Acme Coffee Roasters LLC, %v", first.File, err)
	}
	if again := deliver(t, pool, s, doc.Number); again != first {
		t.Errorf("the second time gives %s, want the first file, %s", again.File, first.File)
	}
	if len(s.content) != 1 {
		t.Errorf("there are %d files for one document", len(s.content))
	}
	if left, err := statements.Undelivered(t.Context(), pool); err != nil || len(left) != 0 {
		t.Errorf("after that, %v have no file, %v", left, err)
	}
	if _, err := statements.Deliver(t.Context(), pool, s, "MS-2027-000999", april); !errors.Is(err, statements.ErrNotFound) {
		t.Errorf("the file of a document that isn't there: %v, want ErrNotFound", err)
	}
}

func TestNoFileNoPromise(t *testing.T) {
	pool, m, s := newTables(t), newMerchants(), newShelf(april)
	doc := issue(t, pool, m, march(t, "M-4", 1500), april)
	full := errors.New("the drive is full")
	s.afterSave = func() error { clear(s.content); return full }
	if _, err := statements.Deliver(t.Context(), pool, s, doc.Number, april); !errors.Is(err, full) {
		t.Fatalf("Deliver on a full drive: %v, want %v", err, full)
	}
	if f, err := statements.FileOf(t.Context(), pool, doc.Number); !errors.Is(err, statements.ErrNotFound) {
		t.Errorf("the file couldn't be saved, and the table says that it lies in %q, %v", f.File, err)
	}
	s.afterSave = nil
	deliver(t, pool, s, doc.Number)
	promised(t, pool, s, doc.Number, "after the second try")
}

// killed runs Deliver, and stops it right after the file was saved.
func killed(t *testing.T, pool *pgxpool.Pool, s *shelf, number string) {
	t.Helper()
	ctx, kill := context.WithCancel(t.Context())
	s.afterSave = func() error { kill(); return nil }
	_, _ = statements.Deliver(ctx, pool, s, number, april)
	s.afterSave = nil
}

func TestTheCleanUpTakesLeftoversAndNothingElse(t *testing.T) {
	yesterday := april.Add(-24 * time.Hour)
	pool, m, s := newTables(t), newMerchants(), newShelf(yesterday)
	doc := issue(t, pool, m, march(t, "M-4", 1500), april)
	killed(t, pool, s, doc.Number)
	killed(t, pool, s, doc.Number)
	deliver(t, pool, s, doc.Number)
	if _, err := statements.Sweep(t.Context(), pool, s, time.Hour, april); err != nil {
		t.Fatal(err)
	}
	if len(s.content) != 1 {
		t.Errorf("after the clean-up, there are %d files for one document", len(s.content))
	}
	promised(t, pool, s, doc.Number, "after the clean-up")
}

func TestTheCleanUpLeavesYoungFiles(t *testing.T) {
	pool, s := newTables(t), newShelf(april.Add(-5*time.Second))
	if err := s.Save(t.Context(), "MS-2027-000001-X.pdf", []byte("%PDF-")); err != nil {
		t.Fatal(err)
	}
	deleted, err := statements.Sweep(t.Context(), pool, s, time.Hour, april)
	if err != nil || len(deleted) != 0 {
		t.Errorf("a file that was saved 5 seconds ago was deleted: %v, %v. Its row may be on the way", deleted, err)
	}
	if _, err := statements.Sweep(t.Context(), pool, s, time.Minute, april); !errors.Is(err, statements.ErrGrace) {
		t.Errorf("a clean-up with a grace of one minute: %v, want ErrGrace. Deliver may take that long", err)
	}
}

func TestADocumentIsDeliveredDuringTheCleanUp(t *testing.T) {
	yesterday := april.Add(-24 * time.Hour)
	for _, tt := range []struct {
		when string
		hook func(s *shelf, work func())
	}{
		{"just before the clean-up gets its list of files", func(s *shelf, work func()) { s.beforeList = work }},
		{"just after the clean-up got its list of files", func(s *shelf, work func()) { s.afterList = work }},
	} {
		t.Run(tt.when, func(t *testing.T) {
			pool, m, s := newTables(t), newMerchants(), newShelf(yesterday)
			doc := issue(t, pool, m, march(t, "M-4", 1500), april)
			killed(t, pool, s, doc.Number) // a leftover from yesterday, for the same document
			tt.hook(s, func() { deliver(t, pool, s, doc.Number) })
			if _, err := statements.Sweep(t.Context(), pool, s, time.Hour, april); err != nil {
				t.Fatal(err)
			}
			promised(t, pool, s, doc.Number, "when the file was saved "+tt.when)
		})
	}
}
