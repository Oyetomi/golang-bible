// Wire runs measure/record in the program of chapter 1 and in this one, and
// compares the answers byte by byte.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	before := flag.String("before", "", "the program at the end of chapter 1")
	flag.Parse()
	log.SetFlags(0)
	const program = "measure/record/main.go"
	source, err := os.ReadFile(program)
	if err != nil {
		log.Fatal(err)
	}
	copied := filepath.Join(*before, program)
	if err := os.MkdirAll(filepath.Dir(copied), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(copied, source, 0o644); err != nil {
		log.Fatal(err)
	}
	old, new := record(*before), record(".")
	if len(old) != len(new) {
		log.Fatalf("%d answers before and %d after", len(old), len(new))
	}
	same := 0
	var different []string
	for i := range old {
		if old[i] == new[i] {
			same++
			continue
		}
		request, before, _ := strings.Cut(old[i], " => ")
		_, after, _ := strings.Cut(new[i], " => ")
		different = append(different, fmt.Sprintf("%s\n  chapter 1: %s\n  now:       %s", request, before, after))
	}
	fmt.Printf("%d requests. Status, headers and body are the same, byte for byte: %d. Different: %d.\n", len(old), same, len(different))
	for _, d := range different {
		fmt.Printf("\n%s\n", d)
	}
}

// record returns one line for each request.
func record(dir string) []string {
	cmd := exec.Command("go", "run", "./measure/record")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}
