package contextmap

import (
	"io/fs"
	"slices"
)

// Forbidden returns a sentence for every import that isn't on the map. Root is the folder
// with go.mod.
//
// This is a draft. It compares folders, and the map is about parts.
func Forbidden(root fs.FS, uses map[string][]string) ([]string, error) {
	arrows, err := arrows(root)
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, a := range arrows {
		may, known := uses[a.from]
		if known && !slices.Contains(may, a.to) {
			bad = append(bad, a.from+" may not use "+a.to)
		}
	}
	return bad, nil
}
