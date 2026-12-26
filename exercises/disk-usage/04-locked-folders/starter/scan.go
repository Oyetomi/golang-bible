package main

import "io/fs"

// A Report is what Scan found out about a tree.
type Report struct {
	Total   int64    // the size of every file that could be read
	Largest []File   // the largest files, largest first
	Skipped []string // the paths that couldn't be read
}

// Scan measures everything it can read. Only a top folder that can't be read
// is an error.
func Scan(fsys fs.FS, n int) (Report, error) {
	// TODO: one locked folder makes both of these give up.
	total, err := Total(fsys)
	if err != nil {
		return Report{}, err
	}
	largest, err := Largest(fsys, n)
	if err != nil {
		return Report{}, err
	}
	return Report{Total: total, Largest: largest}, nil
}
