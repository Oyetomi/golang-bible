// Nolock takes the advisory lock out of the migration runner, in a temporary copy,
// and lets several programs start at the same moment, again and again.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	file = "internal/disputes/pgstore/migrate.go"
	lock = "if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {"
	none = "if _, err := tx.Exec(ctx, `SELECT $1::int`, migrationLock); err != nil {"
)

func main() {
	runs := flag.Int("runs", 30, "how often to start the programs together")
	flag.Parse()
	if err := measure(*runs); err != nil {
		log.Fatal(err)
	}
}

func measure(runs int) (err error) {
	dir, err := os.MkdirTemp("", "measure-nolock-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err := os.CopyFS(dir, os.DirFS(".")); err != nil {
		return err
	}
	name := filepath.Join(dir, file)
	source, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if n := strings.Count(string(source), lock); n != 1 {
		return fmt.Errorf("%s takes the lock %d times; want once", file, n)
	}
	for _, kind := range []struct{ name, text string }{
		{"with the lock", string(source)},
		{"without the lock", strings.Replace(string(source), lock, none, 1)},
	} {
		if err := os.WriteFile(name, []byte(kind.text), 0o644); err != nil {
			return err
		}
		failed, said, err := try(dir, runs)
		if err != nil {
			return err
		}
		fmt.Printf("%-18s failed %d of %d times\n", kind.name, failed, runs)
		if said != "" {
			fmt.Printf("  %s\n", said)
		}
	}
	return nil
}

var (
	bad = regexp.MustCompile(`(?m)^    --- FAIL: TestMigrate/eight`)
	why = regexp.MustCompile(`migration \S+: ERROR: .*?\(SQLSTATE \w+\)`)
)

func try(dir string, runs int) (failed int, said string, err error) {
	cmd := exec.Command("go", "test", "./internal/disputes/pgstore", "-run=TestMigrate/eight", fmt.Sprint("-count=", runs))
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	failed = len(bad.FindAll(out, -1))
	if err != nil && failed == 0 {
		return 0, "", fmt.Errorf("%w\n%s", err, out)
	}
	return failed, why.FindString(string(out)), nil
}
