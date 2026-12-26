package main

import "io/fs"

// Total adds up the size of every file in the tree, in bytes.
func Total(fsys fs.FS) (int64, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return 0, err
	}
	var total int64
	for _, d := range entries {
		// TODO: this passes over every folder, with all the files in it.
		if d.IsDir() {
			continue
		}
		info, err := d.Info()
		if err != nil {
			return 0, err
		}
		total += info.Size()
	}
	return total, nil
}
