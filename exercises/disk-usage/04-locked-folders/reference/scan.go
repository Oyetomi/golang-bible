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
	var report Report
	var files []File
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == "." {
				return err
			}
			report.Skipped = append(report.Skipped, path)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil { // for example, deleted a moment ago
			report.Skipped = append(report.Skipped, path)
			return nil
		}
		report.Total += info.Size()
		files = append(files, File{Path: path, Size: info.Size()})
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	report.Largest = biggest(files, n)
	return report, nil
}
