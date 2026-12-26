package contextmap

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Forbidden returns a sentence for every import that isn't on the map. Root is the folder
// with go.mod.
func Forbidden(root fs.FS, uses map[string][]string) ([]string, error) {
	arrows, err := arrows(root)
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, a := range arrows {
		from, to := partOf(a.from), partOf(a.to)
		_, fromKnown := uses[from]
		_, toKnown := uses[to]
		switch may := allowed(uses, a.from); {
		case from == to:
			// What a part does in its own rooms is its own business.
		case !fromKnown && !toKnown:
			// Neither is on the map, so we have promised nothing about them.
		case !fromKnown:
			bad = append(bad, fmt.Sprintf("%s: %s uses %s and isn't on the map.\n\tGive it a line in internal/contextmap/map.go first.", a.at, from, to))
		case !slices.Contains(may, to):
			bad = append(bad, fmt.Sprintf("%s: %s may not use %s, only %s.\n\tLet %s say what it needs, in a small type or an interface of its own, and join the two in cmd/.\n\tIf the map is wrong, change internal/contextmap/map.go, with both sides.",
				a.at, from, to, list(may), from))
		case a.to != to:
			bad = append(bad, fmt.Sprintf("%s: %s reaches into %s. Use its front door, internal/%s.", a.at, from, a.to, to))
		}
	}
	return bad, nil
}

// allowed returns what a package may use: the line of its part, and those of the folders
// between the part and itself.
func allowed(uses map[string][]string, pkg string) (may []string) {
	for ; pkg != "."; pkg = path.Dir(pkg) {
		may = append(may, uses[pkg]...)
	}
	return may
}

func list(parts []string) string {
	if len(parts) == 0 {
		return "the standard library and what others have written"
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}
