// Report is the finance team's program, on three mornings. Finance reads our events and
// adds up what's in dispute. On Tuesday evening, we give a field a better name.
//
//	go run ./measure/report
package main

import (
	"encoding/json"
	"fmt"
)

// What finance has copied from our contract. Its program is their own.
type oldOpened struct {
	DisputeID string `json:"dispute_id"`
	Cents     int64  `json:"amount_cents"`
	Currency  string `json:"currency"`
}

// The same, after finance has changed its program, too.
type newOpened struct {
	DisputeID string `json:"dispute_id"`
	Minor     int64  `json:"amount_minor"`
	Currency  string `json:"currency"`
}

func main() {
	old := []string{
		`{"dispute_id":"D-17","amount_cents":4250,"currency":"USD"}`,
		`{"dispute_id":"D-18","amount_cents":12000,"currency":"USD"}`,
	}
	renamed := []string{
		`{"dispute_id":"D-19","amount_minor":990,"currency":"USD"}`,
		`{"dispute_id":"D-20","amount_minor":31500,"currency":"USD"}`,
	}
	fmt.Println("Tuesday: our events have amount_cents")
	report(old, func(o oldOpened) (string, int64) { return o.DisputeID, o.Cents })
	fmt.Println("Wednesday: we say amount_minor, and finance knows nothing of it")
	report(renamed, func(o oldOpened) (string, int64) { return o.DisputeID, o.Cents })
	fmt.Println("Thursday: finance reads amount_minor, and adds up the whole week")
	report(append(old, renamed...), func(o newOpened) (string, int64) { return o.DisputeID, o.Minor })
}

func report[T any](events []string, read func(T) (string, int64)) {
	var sum int64
	failed := 0
	for _, data := range events {
		var e T
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			failed++
			continue
		}
		id, minor := read(e)
		fmt.Printf("  %s %9.2f\n", id, float64(minor)/100) // only for people to read
		sum += minor
	}
	fmt.Printf("  sum  %9.2f   errors: %d\n\n", float64(sum)/100, failed)
}
