package main

import (
	"cmp"
	"io/fs"
	"slices"
)

// A File is one file in the tree.
type File struct {
	Path string
	Size int64 // in bytes
}

// Largest returns the n largest files, largest first. Files of the same size
// are in the order of their path.
func Largest(fsys fs.FS, n int) ([]File, error) {
	var files []File
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, File{Path: path, Size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return biggest(files, n), nil
}

// biggest sorts files and returns the first n.
func biggest(files []File, n int) []File {
	slices.SortFunc(files, func(a, b File) int {
		return cmp.Or(
			cmp.Compare(b.Size, a.Size), // b first, so large comes before small
			cmp.Compare(a.Path, b.Path),
		)
	})
	return files[:min(n, len(files))]
}
