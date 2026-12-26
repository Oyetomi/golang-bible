package main

import (
	"cmp"
	"log"
	"slices"
	"time"
)

// worklist returns the cases that still need evidence and until when, the most
// urgent first.
func worklist(all []Notice) []string {
	type item struct {
		ref   string
		until time.Time
	}
	var open []item
	done := map[string]bool{}
	for _, n := range all {
		switch n.St {
		case "CHARGEBACK":
			until, err := n.answerBy()
			if err != nil {
				log.Fatal(err)
			}
			open = append(open, item{n.CaseRef, until})
		case "REBUTTED", "CLOSED":
			done[n.CaseRef] = true
		}
	}
	slices.SortFunc(open, func(a, b item) int {
		return cmp.Or(a.until.Compare(b.until), cmp.Compare(a.ref, b.ref))
	})
	var cases []string
	for _, i := range open {
		if !done[i.ref] {
			cases = append(cases, i.ref+" until "+i.until.Format("2 Jan 15:04"))
		}
	}
	return cases
}
