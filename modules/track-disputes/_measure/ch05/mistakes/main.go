// Mistakes plants twelve mistakes in the program, one at a time, each in a fresh
// copy. For each it says which layer of tests notices it.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	"meridian/measure/internal/layer"
	"meridian/measure/internal/plant"
)

func main() {
	log.SetFlags(0)
	fmt.Print("without a mistake:")
	dir, remove := fresh(nil)
	for _, l := range layer.All {
		r, err := l.Test(dir)
		if err != nil {
			log.Fatal(err)
		}
		if len(r.Failed) > 0 {
			log.Fatalf("%s fails already: %q", l.Name, r.Failed)
		}
		fmt.Printf("  %s %d passed", l.Name, r.Passed)
	}
	remove()
	fmt.Print("\n\n")

	row := func(cells ...string) {
		fmt.Printf("%-12s %-47s", cells[0], cells[1])
		for _, c := range cells[2:] {
			fmt.Printf(" %-10s", c)
		}
		fmt.Println()
	}
	head := []string{"about", "mistake"}
	for _, l := range layer.All {
		head = append(head, l.Name)
	}
	row(head...)

	var details strings.Builder
	noticed := map[string]int{}
	alone := map[string]int{}
	nobody, wrong := 0, 0
	for _, m := range mistakes {
		dir, remove := fresh(&m)
		cells := []string{m.about, m.what}
		var by []string
		fmt.Fprintf(&details, "\n%s\n", m.what)
		for _, l := range layer.All {
			r, err := l.Test(dir)
			if err != nil {
				log.Fatalf("%s: %v", m.what, err)
			}
			if len(r.Failed) == 0 {
				cells = append(cells, ".")
				continue
			}
			by = append(by, l.Name)
			noticed[l.Name]++
			cells = append(cells, fmt.Sprintf("%d fail", len(r.Failed)))
			fmt.Fprintf(&details, "  %-10s %s\n             %s\n", l.Name, r.Failed[0].Test, r.Failed[0].Said)
		}
		remove()
		switch len(by) {
		case 0:
			nobody++
			details.WriteString("  nobody noticed\n")
		case 1:
			alone[by[0]]++
		}
		if got := strings.Join(by, " "); got != m.guess {
			wrong++
			fmt.Fprintf(&details, "  we had expected: %s\n", cmpOr(m.guess, "nobody"))
		}
		row(cells...)
	}
	count := []string{"", "noticed"}
	only := []string{"", "noticed by no other layer"}
	for _, l := range layer.All {
		count = append(count, fmt.Sprint(noticed[l.Name]))
		only = append(only, fmt.Sprint(alone[l.Name]))
	}
	fmt.Println()
	row(count...)
	row(only...)
	fmt.Printf("\nnoticed by nobody: %d of %d. Our guess was wrong for %d.\n", nobody, len(mistakes), wrong)
	fmt.Print("\nThe first test that failed in each layer, and what it said first:\n", details.String())
}

func cmpOr(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// fresh plants m in a new copy of the program.
func fresh(m *mistake) (dir string, remove func()) {
	var edits []plant.Edit
	if m != nil {
		edits = m.edits
	}
	dir, err := plant.Fresh(edits...)
	if err != nil {
		log.Fatal(err)
	}
	if m != nil && m.then != nil {
		cmd := exec.Command(m.then[0], m.then[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Fatalf("%s: %v\n%s", m.what, err, out)
		}
	}
	return dir, func() { _ = os.RemoveAll(dir) }
}
