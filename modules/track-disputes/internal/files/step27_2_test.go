package files_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"meridian/internal/files"
)

func newDir(t *testing.T) (*files.Dir, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "statements")
	d, err := files.NewDir(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d, path
}

func TestAFileComesBackAsItWas(t *testing.T) {
	d, _ := newDir(t)
	for _, content := range [][]byte{[]byte("first"), {}, bytes.Repeat([]byte("long "), 100_000)} {
		if err := d.Save(t.Context(), "MS-2027-000001.pdf", content); err != nil {
			t.Fatal(err)
		}
		got, err := d.Open(t.Context(), "MS-2027-000001.pdf")
		if err != nil || !bytes.Equal(got, content) {
			t.Errorf("saved %d bytes and got %d back, %v", len(content), len(got), err)
		}
	}
	list, err := d.List(t.Context())
	if err != nil || len(list) != 1 || list[0].Size != 500_000 || list[0].SavedAt.IsZero() {
		t.Errorf("the list is %+v, %v; want one file of 500,000 bytes", list, err)
	}
	for range 2 {
		if err := d.Delete(t.Context(), "MS-2027-000001.pdf"); err != nil {
			t.Errorf("deleting, and deleting again: %v", err)
		}
	}
	if _, err := d.Open(t.Context(), "MS-2027-000001.pdf"); !errors.Is(err, files.ErrNotFound) {
		t.Errorf("after that, opening it: %v, want ErrNotFound", err)
	}
}

func TestNobodySeesHalfAFile(t *testing.T) {
	d, _ := newDir(t)
	versions := [][]byte{bytes.Repeat([]byte("a"), 3<<20), bytes.Repeat([]byte("b"), 3<<20)}
	if err := d.Save(t.Context(), "report.pdf", versions[0]); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(stop)
		for i := range 40 {
			if err := d.Save(t.Context(), "report.pdf", versions[i%2]); err != nil {
				t.Error(err)
				return
			}
		}
	})
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				got, err := d.Open(t.Context(), "report.pdf")
				if err != nil || !bytes.Equal(got, versions[0]) && !bytes.Equal(got, versions[1]) {
					t.Errorf("somebody opened the file while it was being saved, and got %d of %d bytes, %v", len(got), len(versions[0]), err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestAFailedSaveLeavesTheOldFile(t *testing.T) {
	d, path := newDir(t)
	if err := d.Save(t.Context(), "old.pdf", []byte("old")); err != nil {
		t.Fatal(err)
	}
	// A folder can't be replaced by a file, so the last step of Save has to fail.
	if err := os.MkdirAll(filepath.Join(path, "taken.pdf", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(t.Context(), "taken.pdf", []byte("new")); err == nil {
		t.Fatal("saving over a folder worked")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("after a failed save, %d things lie in the folder, want 2: the unfinished file wasn't taken away", len(entries))
	}
	if got, err := d.Open(t.Context(), "old.pdf"); err != nil || string(got) != "old" {
		t.Errorf("the other file is %q, %v", got, err)
	}
}

func TestLeftoversOfKilledPrograms(t *testing.T) {
	_, path := newDir(t)
	for name, age := range map[string]time.Duration{".unfinished-old": 2 * time.Hour, ".unfinished-young": time.Minute, "report.pdf": 2 * time.Hour} {
		file := filepath.Join(path, name)
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, time.Time{}, time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	d, err := files.NewDir(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for name, want := range map[string]bool{".unfinished-old": false, ".unfinished-young": true, "report.pdf": true} {
		if _, err := os.Stat(filepath.Join(path, name)); (err == nil) != want {
			t.Errorf("after the folder was opened again, %s is there: %t, want %t", name, err == nil, want)
		}
	}
	if list, err := d.List(t.Context()); err != nil || len(list) != 1 {
		t.Errorf("the list shows %d files, %v; want report.pdf alone", len(list), err)
	}
}

func TestNamesThatLeadSomewhereElse(t *testing.T) {
	d, path := newDir(t)
	for _, name := range []string{"", ".", "..", "../secret", "/etc/passwd", "a/b", `a\b`, ".hidden", "a\x00b", strings.Repeat("a", 201)} {
		if err := d.Save(t.Context(), name, []byte("x")); !errors.Is(err, files.ErrName) {
			t.Errorf("saving under the name %q: %v, want ErrName", name, err)
		}
		if _, err := d.Open(t.Context(), name); !errors.Is(err, files.ErrName) {
			t.Errorf("opening the name %q: %v, want ErrName", name, err)
		}
	}
	if there, err := os.ReadDir(filepath.Dir(path)); err != nil || len(there) != 1 {
		t.Errorf("%d things lie beside the folder, %v; want nothing but the folder", len(there), err)
	}
}
