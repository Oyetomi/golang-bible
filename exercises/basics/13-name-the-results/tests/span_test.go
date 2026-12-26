package span

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"
)

func TestRange(t *testing.T) {
	for name, in := range map[string][3]int{
		"already in order":                 {3, 4, 9},
		"the lowest can come last":         {9, 4, 3},
		"the highest can be in the middle": {3, 9, 4},
	} {
		t.Run(name, func(t *testing.T) {
			low, high := Range(in[0], in[1], in[2])
			if low != 3 || high != 9 {
				t.Errorf("Range(%d, %d, %d) = %d, %d; want 3, 9", in[0], in[1], in[2], low, high)
			}
		})
	}
	t.Run("the signature names both results", func(t *testing.T) {
		if got := resultNames(t, "Range"); !slices.Equal(got, []string{"lowest", "highest"}) {
			t.Errorf("the results of Range are named %q, want lowest and highest", got)
		}
	})
}

func resultNames(t *testing.T, fn string) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, path := range files {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Name.Name != fn || f.Type.Results == nil {
				continue
			}
			for _, field := range f.Type.Results.List {
				for _, name := range field.Names {
					names = append(names, name.Name)
				}
			}
		}
	}
	return names
}
