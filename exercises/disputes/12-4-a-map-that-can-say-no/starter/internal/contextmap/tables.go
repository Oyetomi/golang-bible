package contextmap

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	makesTable = regexp.MustCompile(`\bCREATE TABLE (?:IF NOT EXISTS )?"?(\w+)`)
	usesTable  = regexp.MustCompile(`\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES|TRUNCATE)\s+(?:ONLY\s+|IF NOT EXISTS\s+)?"?(\w+)`)
)

// A query is some SQL, in a file of its own or in a string of a Go file.
type query struct{ part, at, sql string }

// Strangers returns a sentence for every piece of SQL that names a table of another part.
// A table belongs to the part that makes it.
func Strangers(root fs.FS, shared []string) ([]string, error) {
	queries, err := queries(root)
	if err != nil {
		return nil, err
	}
	owners := map[string][]string{}
	for _, q := range queries {
		for _, m := range makesTable.FindAllStringSubmatch(q.sql, -1) {
			owners[m[1]] = append(owners[m[1]], q.part)
		}
	}
	var bad []string
	for _, q := range queries {
		var said []string
		for _, m := range usesTable.FindAllStringSubmatch(q.sql, -1) {
			table := m[1]
			owner := owners[table]
			if len(owner) == 0 || slices.Contains(owner, q.part) || slices.Contains(shared, table) || slices.Contains(said, table) {
				continue
			}
			said = append(said, table)
			bad = append(bad, fmt.Sprintf("%s: %s uses the table %s, which belongs to %s.\n\tAsk %s for what you need. When it changes its tables, nobody will think of you.", q.at, q.part, table, owner[0], owner[0]))
		}
	}
	return bad, nil
}

// queries returns the SQL files and the strings in all Go files below internal/ and cmd/.
func queries(root fs.FS) (all []query, err error) {
	for _, top := range []string{"internal", "cmd"} {
		err := fs.WalkDir(root, top, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(name, "_test.go") {
				return err
			}
			isSQL, isGo := strings.HasSuffix(name, ".sql"), strings.HasSuffix(name, ".go")
			if !isSQL && !isGo {
				return nil
			}
			text, err := fs.ReadFile(root, name)
			if err != nil {
				return err
			}
			part := partOf(strings.TrimPrefix(name, "internal/"))
			if isSQL {
				all = append(all, query{part, name, string(text)})
				return nil
			}
			files := token.NewFileSet()
			file, err := parser.ParseFile(files, name, text, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if s, ok := n.(*ast.BasicLit); ok && s.Kind == token.STRING {
					if sql, err := strconv.Unquote(s.Value); err == nil {
						all = append(all, query{part, fmt.Sprintf("%s:%d", name, files.Position(s.Pos()).Line), sql})
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}
