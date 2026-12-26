package contextmap_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"meridian/internal/contextmap"
)

// small is a map for the made-up programs of this test.
var small = map[string][]string{
	"disputes":         {"money"},
	"disputes/httpapi": {"api"},
	"ledger":           {"money"},
	"notify":           {"money"},
	"money":            {},
}

// program makes a source tree. Files are given as a path, and what the file imports.
func program(files map[string][]string) fstest.MapFS {
	tree := fstest.MapFS{
		"go.mod":             {Data: []byte("module meridian\n\ngo 1.27\n")},
		"cmd/disputesd/a.go": {Data: []byte("package main\n\nimport _ \"meridian/internal/disputes/pgstore\"\n")},
	}
	for name, imports := range files {
		text := "package p\n\nimport (\n"
		for _, i := range imports {
			text += "\t\"" + i + "\"\n"
		}
		tree[name] = &fstest.MapFile{Data: []byte(text + ")\n")}
	}
	return tree
}

func TestForbidden(t *testing.T) {
	look := func(t *testing.T, files map[string][]string) []string {
		t.Helper()
		bad, err := contextmap.Forbidden(program(files), small)
		if err != nil {
			t.Fatalf("Forbidden returned the error %v; want none", err)
		}
		return bad
	}
	quiet := func(t *testing.T, files map[string][]string) {
		t.Helper()
		if bad := look(t, files); len(bad) != 0 {
			t.Errorf("nothing is wrong here, and Forbidden says\n%s", strings.Join(bad, "\n"))
		}
	}
	// loud wants one complaint, with all of these words in it.
	loud := func(t *testing.T, files map[string][]string, words ...string) {
		t.Helper()
		bad := look(t, files)
		if len(bad) != 1 {
			t.Fatalf("Forbidden says %d things; want 1\n%s", len(bad), strings.Join(bad, "\n"))
		}
		for _, w := range words {
			if !strings.Contains(bad[0], w) {
				t.Errorf("Forbidden says\n%s\nand %q isn't in there", bad[0], w)
			}
		}
	}

	t.Run("a part may use what the map allows, and the standard library, and what others have written", func(t *testing.T) {
		quiet(t, map[string][]string{
			"internal/ledger/ledger.go": {"context", "github.com/jackc/pgx/v5", "meridian/internal/money"},
			"internal/money/money.go":   {"errors"},
		})
	})
	t.Run("an import that isn't on the map is named with its file, its line and both parts", func(t *testing.T) {
		loud(t, map[string][]string{
			"internal/ledger/ledger.go": {"context", "meridian/internal/disputes", "meridian/internal/money"},
		}, "internal/ledger/ledger.go:5", "ledger", "disputes")
	})
	t.Run("and the sentence says what the part may use instead", func(t *testing.T) {
		loud(t, map[string][]string{"internal/notify/notify.go": {"meridian/internal/ledger"}}, "notify", "ledger", "money")
	})
	t.Run("the folders of one part may use each other", func(t *testing.T) {
		quiet(t, map[string][]string{
			"internal/disputes/pgstore/pgstore.go": {"meridian/internal/disputes", "meridian/internal/disputes/pgstore/db", "meridian/internal/money"},
		})
	})
	t.Run("a folder can have a line of its own, and that line doesn't count for its neighbours", func(t *testing.T) {
		quiet(t, map[string][]string{"internal/disputes/httpapi/api.go": {"meridian/api", "meridian/internal/money"}})
		loud(t, map[string][]string{"internal/disputes/dispute.go": {"meridian/api"}}, "internal/disputes/dispute.go:4", "api")
	})
	t.Run("nobody walks around the front door", func(t *testing.T) {
		loud(t, map[string][]string{"internal/ledger/ledger.go": {"meridian/internal/money/rates"}}, "internal/ledger/ledger.go:4", "money/rates")
	})
	t.Run("a name that only begins like an allowed one is something else", func(t *testing.T) {
		loud(t, map[string][]string{
			"internal/ledger/ledger.go":     {"meridian/internal/disputesx"},
			"internal/disputesx/x.go":       {"errors"},
			"internal/disputes/dispute.go":  {"meridian/internal/money"},
			"internal/moneyfriend/money.go": {"errors"},
		}, "disputesx")
	})
	t.Run("a new part needs a line before it may use a part that has one", func(t *testing.T) {
		loud(t, map[string][]string{"internal/risk/risk.go": {"meridian/internal/disputes"}}, "internal/risk/risk.go:4", "risk")
	})
	t.Run("two parts that aren't on the map are none of its business", func(t *testing.T) {
		quiet(t, map[string][]string{"internal/outbox/outbox.go": {"meridian/internal/messaging"}})
	})
	t.Run("programs may use everything, and so may tests", func(t *testing.T) {
		quiet(t, map[string][]string{
			"cmd/other/main.go":              {"meridian/internal/ledger", "meridian/internal/disputes/pgstore"},
			"internal/ledger/ledger_test.go": {"meridian/internal/disputes"},
		})
	})
	t.Run("a tree without internal/ is an error, and not a success", func(t *testing.T) {
		if _, err := contextmap.Forbidden(fstest.MapFS{"go.mod": {Data: []byte("module meridian\n")}}, small); err == nil {
			t.Error("Forbidden looked in a folder without any of our code, and was happy; want an error, or a test in the wrong folder would never fail")
		}
	})
}

func TestStrangers(t *testing.T) {
	tree := func(files map[string]string) fstest.MapFS {
		all := fstest.MapFS{
			"internal/disputes/pgstore/migrations/0001_disputes.sql": {Data: []byte("CREATE TABLE disputes (id text);")},
			"internal/ledger/migrations/0001_ledger.sql":             {Data: []byte("CREATE TABLE ledger_lines (entry bigint);")},
			"cmd/disputesd/main.go":                                  {Data: []byte("package main\n")},
		}
		for name, text := range files {
			all[name] = &fstest.MapFile{Data: []byte(text)}
		}
		return all
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string // empty: nothing is wrong
	}{
		{"a part reads and writes its own tables", map[string]string{
			"internal/ledger/book.go": "package ledger\n\nconst q = `INSERT INTO ledger_lines SELECT 1`\n",
		}, ""},
		{"a query of another part's table is named with its line", map[string]string{
			"internal/notify/notify.go": "package notify\n\nconst q = `SELECT status FROM disputes WHERE id = $1`\n",
		}, "internal/notify/notify.go:3"},
		{"a foreign key to another part's table is one, too", map[string]string{
			"internal/ledger/migrations/0002_key.sql": "ALTER TABLE ledger_lines ADD COLUMN dispute text REFERENCES disputes (id);",
		}, "internal/ledger/migrations/0002_key.sql"},
		{"a sentence that has the word in it is no query", map[string]string{
			"internal/notify/notify.go": "package notify\n\n// Letters come from disputes.\nconst text = \"news from disputes\"\n",
		}, ""},
		{"everybody may note their migrations", map[string]string{
			"internal/disputes/pgstore/migrate.go": "package pgstore\n\nconst t = `CREATE TABLE IF NOT EXISTS schema_migrations (name text)`\n",
			"internal/ledger/migrate.go":           "package ledger\n\nconst t = `INSERT INTO schema_migrations VALUES ($1)`\n",
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad, err := contextmap.Strangers(tree(tc.files), contextmap.Shared)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" && len(bad) != 0 {
				t.Errorf("nothing is wrong here, and Strangers says\n%s", strings.Join(bad, "\n"))
			}
			if tc.want != "" && (len(bad) != 1 || !strings.HasPrefix(bad[0], tc.want+":")) {
				t.Errorf("Strangers says %q; want one sentence that begins with %s", bad, tc.want)
			}
		})
	}
}

// TestMeridian compares our own program with our own map.
func TestMeridian(t *testing.T) {
	root := os.DirFS("../..")
	t.Run("every import between parts is on the map", func(t *testing.T) {
		bad, err := contextmap.Forbidden(root, contextmap.Uses)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range bad {
			t.Error(b)
		}
	})
	t.Run("no part touches the tables of another", func(t *testing.T) {
		bad, err := contextmap.Strangers(root, contextmap.Shared)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range bad {
			t.Error(b)
		}
	})
	t.Run("the map has no circle", func(t *testing.T) {
		if circle := circle(contextmap.Uses); circle != nil {
			t.Errorf("internal/contextmap/map.go allows a circle: %s. Then none of these can be understood, tested or moved without the others", strings.Join(circle, " -> "))
		}
	})
}

// circle returns one way that leads from a part back to itself, or nil.
func circle(uses map[string][]string) []string {
	parts := map[string][]string{} // without the lines for single folders
	for from, to := range uses {
		part, _, _ := strings.Cut(from, "/")
		parts[part] = append(parts[part], to...)
	}
	var walk func(way []string) []string
	walk = func(way []string) []string {
		for _, next := range parts[way[len(way)-1]] {
			if at := slices.Index(way, next); at >= 0 {
				return append(way[at:], next)
			}
			if found := walk(append(slices.Clone(way), next)); found != nil {
				return found
			}
		}
		return nil
	}
	for part := range parts {
		if found := walk([]string{part}); found != nil {
			return found
		}
	}
	return nil
}
