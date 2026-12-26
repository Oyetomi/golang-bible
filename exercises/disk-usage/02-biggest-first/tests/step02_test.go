package main

import (
	"fmt"
	"slices"
	"testing"
	"testing/fstest"
)

func TestBiggestFirst(t *testing.T) {
	file := func(size int) *fstest.MapFile { return &fstest.MapFile{Data: make([]byte, size)} }
	home := fstest.MapFS{
		"backup.zip":            file(700),
		"music/song.mp3":        file(90),
		"notes.txt":             file(5),
		"videos/2026/party.mp4": file(4000),
	}
	check := func(t *testing.T, tree fstest.MapFS, n int, want []File) {
		t.Helper()
		got, err := Largest(tree, n)
		switch {
		case err != nil:
			t.Errorf("Largest(files, %d) gave the error %q, want none", n, err)
		case len(got) > n:
			t.Errorf("Largest(files, %d) = %d files, want %d: %v", n, len(got), len(want), want)
		case !slices.Equal(got, want):
			t.Errorf("Largest(files, %d) = %v, want %v", n, got, want)
		}
	}

	t.Run("the largest file comes first", func(t *testing.T) {
		check(t, home, 4, []File{{"videos/2026/party.mp4", 4000}, {"backup.zip", 700}, {"music/song.mp3", 90}, {"notes.txt", 5}})
	})
	t.Run("the list stops after n files", func(t *testing.T) {
		check(t, home, 2, []File{{"videos/2026/party.mp4", 4000}, {"backup.zip", 700}})
	})
	t.Run("files of the same size are in the order of their path", func(t *testing.T) {
		// Sorting by size alone gets a short list right by luck, so use a long one.
		tree := fstest.MapFS{}
		var want []File
		for i := range 40 {
			path := fmt.Sprintf("photo%02d.jpg", i)
			tree[path] = file(100 + i%2)
			if i%2 == 1 && len(want) < 3 {
				want = append(want, File{path, 101})
			}
		}
		check(t, tree, 3, want)
	})
	t.Run("a small folder gives a shorter list", func(t *testing.T) {
		check(t, fstest.MapFS{"notes.txt": file(5)}, 10, []File{{"notes.txt", 5}})
	})
}
