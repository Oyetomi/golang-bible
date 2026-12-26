// Renamed makes typical mistakes in temporary copies of the system, and reports who
// notices each one first.
//
// There are two kinds of copy. One is the system as it is, with SQL that sqlc has
// read. The other has the same store with its SQL in Go strings.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	pgstore = "internal/disputes/pgstore/"
	newFile = pgstore + "migrations/0002_change.sql"
)

// An edit replaces old by new in one file. With an empty old, it makes the file.
type edit struct{ file, old, new string }

type mistake struct {
	name         string
	both         []edit // in both kinds of copy
	sqlc         []edit
	byHand       []edit
	notGenerated bool // sqlc generate wasn't run after the change
}

var mistakes = []mistake{
	{
		name: "a column renamed in the table, not in the SQL",
		both: []edit{{newFile, "", "ALTER TABLE disputes RENAME COLUMN reason TO reason_code;\n"}},
	},
	{
		name: "a column that may be NULL from now on",
		both: []edit{{newFile, "", "ALTER TABLE disputes ALTER COLUMN reason DROP NOT NULL;\n"}},
	},
	{
		name:   "two texts swapped in the INSERT",
		sqlc:   []edit{{pgstore + "queries.sql", "@merchant_id, @payment_id, @amount_cents,", "@payment_id, @merchant_id, @amount_cents,"}},
		byHand: []edit{{pgstore + "pgstore.go", "d.MerchantID, d.PaymentID, d.AmountCents, d.Currency, d.Reason,\n\t\td.Status", "d.PaymentID, d.MerchantID, d.AmountCents, d.Currency, d.Reason,\n\t\td.Status"}},
	},
	{
		name:   "WHERE forgotten in the UPDATE",
		sqlc:   []edit{{pgstore + "queries.sql", "evidence        = @evidence\nWHERE id = @id;", "evidence        = @evidence;"}},
		byHand: []edit{{pgstore + "pgstore.go", "\n\t\tWHERE id = $1`", "`"}},
	},
	{
		name:   "WHERE on the wrong column in the UPDATE",
		sqlc:   []edit{{pgstore + "queries.sql", "evidence        = @evidence\nWHERE id = @id;", "evidence        = @evidence\nWHERE merchant_id = @id;"}},
		byHand: []edit{{pgstore + "pgstore.go", "\n\t\tWHERE id = $1`", "\n\t\tWHERE merchant_id = $1`"}},
	},
	{
		name:   "a query that can't use the index",
		sqlc:   []edit{{pgstore + "queries.sql", "FROM disputes WHERE id = @id", "FROM disputes WHERE trim(id) = @id::text"}},
		byHand: []edit{{pgstore + "pgstore.go", "FROM disputes WHERE id = $1`", "FROM disputes WHERE trim(id) = $1`"}},
	},
	{
		name:         "the SQL changed, the generator not run",
		sqlc:         []edit{{pgstore + "queries.sql", "SELECT * FROM disputes WHERE id = @id", "SELECT * FROM disputes WHERE id = upper(@id)"}},
		notGenerated: true,
	},
}

func main() {
	if err := measure(); err != nil {
		log.Fatal(err)
	}
}

func measure() error {
	dir, err := os.MkdirTemp("", "measure-renamed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Without a mistake, nobody may complain. Otherwise the rest means nothing.
	for _, byHand := range []bool{false, true} {
		who, said, err := try(filepath.Join(dir, "none"), mistake{}, byHand)
		if err != nil {
			return err
		}
		if who != nobody {
			return fmt.Errorf("without any mistake (SQL by hand: %t), %s complained: %s", byHand, who, said)
		}
	}
	fmt.Println("Without a mistake, nobody complains in either copy.")
	for i, m := range mistakes {
		fmt.Printf("\n%s\n", m.name)
		var (
			wg   sync.WaitGroup
			who  [2]string
			said [2]string
			errs [2]error
		)
		wg.Go(func() { who[0], said[0], errs[0] = try(filepath.Join(dir, fmt.Sprint(i, "sqlc")), m, false) })
		if m.both == nil && m.byHand == nil {
			who[1] = "can't happen: there is no generator"
		} else {
			wg.Go(func() { who[1], said[1], errs[1] = try(filepath.Join(dir, fmt.Sprint(i, "strings")), m, true) })
		}
		wg.Wait()
		if err := errors.Join(errs[:]...); err != nil {
			return fmt.Errorf("%s: %w", m.name, err)
		}
		for n, kind := range []string{"sqlc", "strings"} {
			fmt.Printf("  %-8s %s\n", kind, who[n])
			if said[n] != "" {
				fmt.Printf("           %s\n", said[n])
			}
		}
	}
	return nil
}

const nobody = "nobody"

// try makes a copy with one mistake in it and asks everybody who could notice, the
// quickest one first.
func try(dir string, m mistake, byHand bool) (who, said string, err error) {
	defer os.RemoveAll(dir)
	if err := os.CopyFS(dir, os.DirFS(".")); err != nil {
		return "", "", err
	}
	if err := os.RemoveAll(filepath.Join(dir, "measure")); err != nil {
		return "", "", err
	}
	edits := slices.Concat(m.both, m.sqlc)
	if byHand {
		edits = slices.Concat(m.both, m.byHand)
		if err := errors.Join(
			os.RemoveAll(filepath.Join(dir, pgstore, "db")),
			os.Remove(filepath.Join(dir, pgstore, "queries.sql")),
			os.Remove(filepath.Join(dir, pgstore, "step03_3_test.go")), // it reads queries.sql
			os.CopyFS(filepath.Join(dir, "new"), os.DirFS("measure/renamed/byhand")),
			os.Rename(filepath.Join(dir, "new/store.go"), filepath.Join(dir, pgstore, "pgstore.go")),
		); err != nil {
			return "", "", err
		}
	}
	for _, e := range edits {
		if err := e.apply(dir); err != nil {
			return "", "", err
		}
	}
	type watcher struct {
		name string
		args []string
	}
	inMemory := []string{"go", "test", "./api", "./cmd/disputesctl", "./internal/disputes", "./internal/disputes/httpapi", "./internal/disputes/memstore"}
	watchers := []watcher{
		{"the compiler", []string{"go", "build", "./..."}},
		{"tests with the store in memory", inMemory},
		{"tests with Postgres", []string{"go", "test", "./internal/disputes/pgstore", "./cmd/disputesd"}},
	}
	sqlc := func(command string) []string {
		return []string{"go", "tool", "-modfile=tools.mod", "sqlc", command}
	}
	switch {
	case byHand:
	case m.notGenerated:
		watchers = append(watchers, watcher{"sqlc diff, if somebody runs it", sqlc("diff")})
	default:
		watchers = append([]watcher{{"the generator", sqlc("generate")}}, watchers...)
	}
	for _, w := range watchers {
		cmd := exec.Command(w.args[0], w.args[1:]...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return w.name, line(string(out)), nil
		}
	}
	return nobody, "", nil
}

func (e edit) apply(dir string) error {
	name := filepath.Join(dir, e.file)
	if e.old == "" {
		return os.WriteFile(name, []byte(e.new), 0o644)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if n := strings.Count(string(data), e.old); n != 1 {
		return fmt.Errorf("%s holds %q %d times; want once", e.file, e.old, n)
	}
	return os.WriteFile(name, []byte(strings.Replace(string(data), e.old, e.new, 1)), 0o644)
}

var places = []*regexp.Regexp{
	regexp.MustCompile(`^\S+\.(go|sql):\d+(:\d+)?: .+`), // a message with a place
	regexp.MustCompile(`^--- .+`),                       // the file that differs
}

// line picks the first line that says what's wrong.
func line(out string) string {
	for _, place := range places {
		for l := range strings.Lines(out) {
			if l = strings.TrimSpace(l); place.MatchString(l) {
				return l
			}
		}
	}
	return strings.TrimSpace(out)
}
