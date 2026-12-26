package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestAddItUp(t *testing.T) {
	file := func(size int) *fstest.MapFile { return &fstest.MapFile{Data: make([]byte, size)} }

	cases := []struct {
		name string
		tree fstest.MapFS
		has  string
		want int64
	}{
		{
			"files next to each other are added up",
			fstest.MapFS{"notes.txt": file(120), "photo.jpg": file(3000)},
			"notes.txt (120) and photo.jpg (3000)", 3120,
		},
		{
			"files inside folders count too",
			fstest.MapFS{"notes.txt": file(120), "trips/map.png": file(800), "trips/2026/oslo/boat.jpg": file(5000)},
			"notes.txt (120), trips/map.png (800) and trips/2026/oslo/boat.jpg (5000)", 5920,
		},
		{
			"a folder's own size is left out",
			fstest.MapFS{"trips": {Mode: fs.ModeDir, Data: make([]byte, 4096)}, "trips/map.png": file(800)},
			"the folder trips (4096 itself) and trips/map.png (800)", 800,
		},
		{
			"an empty folder adds up to nothing",
			fstest.MapFS{},
			"no files", 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Total(c.tree)
			if err != nil {
				t.Errorf("Total of a tree with %s gave the error %q, want none", c.has, err)
			} else if got != c.want {
				t.Errorf("Total of a tree with %s = %d, want %d", c.has, got, c.want)
			}
		})
	}

	t.Run("a folder that isn't there gives an error", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Total stopped with a panic: %v. When the folder can't be read, err is set and d is nil, so look at err first", r)
			}
		}()
		missing := os.DirFS(filepath.Join(t.TempDir(), "no-such-folder"))
		if got, err := Total(missing); err == nil {
			t.Errorf("Total of a missing folder = %d and no error, want an error", got)
		}
	})
}
