package main

import (
	"fmt"
	"os"
)

// Each demo prints one of the outputs shown in the chapter.
var demos = []struct {
	name string
	run  func() error
}{
	{"same", demoSame},
	{"shape", demoShape},
	{"repair", demoRepair},
	{"eval", demoEval},
	{"compare", demoCompare},
	{"grade", demoGrade},
	{"search", demoSearch},
	{"usage", demoUsage},
	{"cache", demoCache},
	{"budget", demoBudget},
	{"stream", demoStream},
	{"inject", demoInject},
	{"mask", demoMask},
	{"fail", demoFail},
	{"outage", demoOutage},
	{"drift", demoDrift},
}

func main() {
	want := os.Args[1:]
	for _, d := range demos {
		if len(want) > 0 && want[0] != d.name {
			continue
		}
		if err := d.run(); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", d.name, err)
			os.Exit(1)
		}
	}
}
