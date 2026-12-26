// Mapping measures what it costs to copy a dispute from the rules' type to the
// contract's type, next to the work that surrounds it.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
)

func main() {
	runs := flag.Int("runs", 10, "how often to measure each")
	flag.Parse()
	log.SetFlags(0)
	const test = "internal/disputes/httpapi/bench_test.go"
	source, err := os.ReadFile("measure/mapping/bench_test.go.txt")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(test, source, 0o644); err != nil {
		log.Fatal(err)
	}
	defer os.Remove(test)
	out, err := exec.Command("go", "test", "-run", "^$", "-bench", ".", "-benchtime", "200ms", "-count", strconv.Itoa(*runs), "./internal/disputes/httpapi").CombinedOutput()
	if err != nil {
		log.Fatalf("%v\n%s", err, out)
	}
	fmt.Printf("nanoseconds, %d runs\n%-44s %10s %10s %10s %12s\n", *runs, "", "median", "fastest", "slowest", "allocations")
	for _, b := range [][2]string{
		{"Mapping", "toAPI: copy the dispute into the API type"},
		{"JSON", "write it as JSON"},
		{"Call", "a whole GET through the generated client"},
	} {
		var times []float64
		allocations := ""
		for _, m := range regexp.MustCompile(`(?m)^Benchmark`+b[0]+`\S*\s+\d+\s+([\d.]+) ns/op\s.*\s(\d+) allocs/op`).FindAllSubmatch(out, -1) {
			ns, _ := strconv.ParseFloat(string(m[1]), 64)
			times = append(times, ns)
			allocations = string(m[2])
		}
		if len(times) != *runs {
			log.Fatalf("%s: %d results\n%s", b[0], len(times), out)
		}
		slices.Sort(times)
		median := (times[(len(times)-1)/2] + times[len(times)/2]) / 2
		fmt.Printf("%-44s %10.1f %10.1f %10.1f %12s\n", b[1], median, times[0], times[len(times)-1], allocations)
	}
}
