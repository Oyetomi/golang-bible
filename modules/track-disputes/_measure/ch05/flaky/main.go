// Flaky takes one line out of Migrate and runs the same tests again and again, to
// see how often they notice. Then it does the same with the line.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"meridian/measure/internal/plant"
)

const runs = 40

func main() {
	log.SetFlags(0)
	without := plant.Edit{
		File: "internal/disputes/pgstore/migrate.go",
		Old:  "	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = 0`); err != nil {\n		return err\n	}\n",
	}
	fmt.Println("without the line")
	try("TestService alone", "^TestService$", without)
	try("all tests of the package", ".", without)
	fmt.Println("with the line")
	try("all tests of the package", ".")
}

func try(title, tests string, edits ...plant.Edit) {
	dir, err := plant.Fresh(edits...)
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	build := exec.Command("go", "test", "-race", "-c", "-o", "service.test", "./cmd/disputesd")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		log.Fatalf("%v\n%s", err, out)
	}
	failed, first, line := 0, 0, ""
	for i := range runs {
		cmd := exec.Command(filepath.Join(dir, "service.test"), "-test.run="+tests)
		cmd.Dir = filepath.Join(dir, "cmd/disputesd")
		out, err := cmd.CombinedOutput()
		if err == nil {
			continue
		}
		if failed++; failed == 1 {
			first = i + 1
			for l := range strings.Lines(string(out)) {
				if strings.Contains(l, "_test.go:") {
					line = strings.TrimSpace(l)
					break
				}
			}
		}
	}
	fmt.Printf("  %-25s failed in %d of %d runs\n", title, failed, runs)
	if failed > 0 {
		fmt.Printf("    for the first time in run %d: %s\n", first, line)
	}
}
