package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// A step04FS is a made-up disk with one folder that won't open and one file
// that is listed but gone by the time its size is asked for.
//
// files is a named field on purpose. If MapFS were embedded, step04FS would also
// get every method of MapFS that isn't written below, and those know nothing
// about the lock.
type step04FS struct {
	files  fstest.MapFS
	locked string
	gone   string
}

func (f step04FS) Open(name string) (fs.File, error) {
	switch name {
	case f.locked:
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	case f.gone:
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return f.files.Open(name)
}

// Stat works for a locked folder, as it does on a real disk.
func (f step04FS) Stat(name string) (fs.FileInfo, error) {
	if name == f.gone {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return f.files.Stat(name)
}

func (f step04FS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == f.locked {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	entries, err := f.files.ReadDir(name)
	for i, d := range entries {
		if path.Join(name, d.Name()) == f.gone {
			entries[i] = step04Gone{d}
		}
	}
	return entries, err
}

type step04Gone struct{ fs.DirEntry }

func (d step04Gone) Info() (fs.FileInfo, error) {
	return nil, &fs.PathError{Op: "stat", Path: d.Name(), Err: fs.ErrNotExist}
}

func TestLockedFolders(t *testing.T) {
	file := func(size int) *fstest.MapFile { return &fstest.MapFile{Data: make([]byte, size)} }
	files := fstest.MapFS{
		"backup.zip":        file(700),
		"private/diary.txt": file(9000),
		"tmp/draft.txt":     file(60),
		"videos/party.mp4":  file(4000),
	}
	scan := func(t *testing.T, disk step04FS, n int) Report {
		t.Helper()
		disk.files = files
		got, err := Scan(disk, n)
		if err != nil {
			t.Fatalf("Scan gave up with the error %q, want a report about everything else", err)
		}
		return got
	}

	t.Run("a locked folder doesn't stop the scan", func(t *testing.T) {
		if got := scan(t, step04FS{locked: "private"}, 10); got.Total != 4760 {
			t.Errorf("private is locked and the other files add up to 4760, but Total = %d", got.Total)
		}
	})
	t.Run("the largest files are found around a locked folder", func(t *testing.T) {
		want := []File{{"videos/party.mp4", 4000}, {"backup.zip", 700}}
		if got := scan(t, step04FS{locked: "private"}, 2); !slices.Equal(got.Largest, want) {
			t.Errorf("private is locked and n is 2, but Largest = %v, want %v", got.Largest, want)
		}
	})
	t.Run("the report names the folder that was skipped", func(t *testing.T) {
		if got := scan(t, step04FS{locked: "private"}, 10); !slices.Equal(got.Skipped, []string{"private"}) {
			t.Errorf("private is locked, but Skipped = %q, want [\"private\"]", got.Skipped)
		}
	})
	t.Run("a file that disappears during the scan is skipped too", func(t *testing.T) {
		got := scan(t, step04FS{gone: "tmp/draft.txt"}, 10)
		if !slices.Equal(got.Skipped, []string{"tmp/draft.txt"}) || got.Total != 13700 {
			t.Errorf("tmp/draft.txt is gone, but Skipped = %q and Total = %d, want [\"tmp/draft.txt\"] and 13700", got.Skipped, got.Total)
		}
	})
	t.Run("nothing is skipped when everything can be read", func(t *testing.T) {
		if got := scan(t, step04FS{}, 10); len(got.Skipped) != 0 || got.Total != 13760 {
			t.Errorf("nothing is locked, but Skipped = %q and Total = %d, want none and 13760", got.Skipped, got.Total)
		}
	})
	t.Run("a locked top folder is an error", func(t *testing.T) {
		if got, err := Scan(step04FS{files: files, locked: "."}, 10); err == nil {
			t.Errorf("the top folder is locked, but Scan = %+v and no error", got)
		}
	})
	t.Run("a missing top folder is an error", func(t *testing.T) {
		missing := os.DirFS(filepath.Join(t.TempDir(), "no-such-folder"))
		if got, err := Scan(missing, 10); err == nil {
			t.Errorf("the top folder isn't there, but Scan = %+v and no error", got)
		}
	})
}
