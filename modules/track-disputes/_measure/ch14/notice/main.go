// Notice makes small changes in the old code, one at a time, and says which set
// of recorded nights notices each of them. It never writes to the source: go run
// takes the changed file from a temporary folder with -overlay.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const source = "legacy/fees/fees.go"

var changes = []struct{ what, from, to string }{
	{"above $1,000.00 becomes from $1,000.00", "r.Cents > 100000 {", "r.Cents >= 100000 {"},
	{"no rounding down to 5 cents", "fee = fee / 5 * 5", "fee = fee / 1 * 1"},
	{"Kestrel's extra for M-1 only", `strings.HasPrefix(r.Merchant, "M-1")`, `strings.HasPrefix(r.Merchant+";", "M-1;")`},
	{"proc_err isn't understood", `r.Reason == "proc_err"`, `r.Reason == "proc_er"`},
	{"M-22 has no limit", `kind == "l" && fee > limits[r.Merchant]`, `kind == "x" && fee > limits[r.Merchant]`},
	{"M-30 pays the normal price", `"M-30": "o"`, `"M-30": "-"`},
	{"the test shop pays", `"M-21": "f"`, `"M-21": "-"`},
	{"second round free, old merchants", "fee = fee + 900", "fee = fee + 0"},
	{"extra from the tenth dispute", "Count[r.Merchant] > 10", "Count[r.Merchant] > 9"},
	{"free disputes don't count", "			// free ones", ""},
	{"no promise about December", "Now().Month() != time.December", "Now().Month() != 13"},
	{"0.35% in whole numbers", "int64(float64(r.Cents)*percent/100)", "r.Cents*35/10000"},
	{"gold merchants pay more", "fee = 700", "fee = 800"},
	{"the old layout uses a point", `+ "," +`, `+ "." +`},
}

func main() {
	text, err := os.ReadFile(source)
	if err != nil {
		log.Fatal(err)
	}
	tmp, err := os.MkdirTemp("", "notice-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	before := probe(tmp, string(text))
	sets := []string{"three real nights", "made-up nights", "a made-up year"}
	fmt.Printf("%-40s", "the change")
	for _, s := range sets {
		fmt.Printf(" %18s", s)
	}
	fmt.Println()
	var total [3]int
	for _, c := range changes {
		changed := strings.Replace(string(text), c.from, c.to, 1)
		if strings.HasPrefix(c.what, "free disputes") {
			changed = countOnlyPaid(string(text))
		}
		if changed == string(text) {
			log.Fatalf("%s: the code to change isn't there", c.what)
		}
		fmt.Printf("%-40s", c.what)
		for i, answer := range probe(tmp, changed) {
			word := "-"
			if answer != before[i] {
				word = "noticed"
				total[i]++
			}
			fmt.Printf(" %18s", word)
		}
		fmt.Println()
	}
	fmt.Printf("%-40s", "noticed")
	for _, n := range total {
		fmt.Printf(" %18s", fmt.Sprintf("%d of %d", n, len(changes)))
	}
	fmt.Println()
}

// countOnlyPaid moves the line that counts to after the disputes that cost
// nothing have been skipped.
func countOnlyPaid(text string) string {
	const count = "\t\tCount[r.Merchant] = Count[r.Merchant] + 1\n"
	const after = "\t\tvar fee int64\n"
	text = strings.Replace(text, count, "", 1)
	return strings.Replace(text, after, count+after, 1)
}

// probe runs the old code with this text as its source.
func probe(tmp, text string) []string {
	file := filepath.Join(tmp, "fees.go")
	real, err := filepath.Abs(source)
	if err != nil {
		log.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {real: file}})
	if err != nil {
		log.Fatal(err)
	}
	for name, data := range map[string][]byte{file: []byte(text), filepath.Join(tmp, "overlay.json"): overlay} {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	out, err := exec.Command("go", "run", "-overlay", filepath.Join(tmp, "overlay.json"), "./measure/probe").CombinedOutput()
	if err != nil {
		log.Fatalf("%v\n%s", err, out)
	}
	return strings.Fields(string(out))
}
