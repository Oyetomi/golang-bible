// Changes makes ten changes to an event, one at a time. For each it asks: what does a
// program read that knows only the old form? What does one read that knows only the new
// form, when an old event comes? And does compat.Losses find it?
//
//	go run ./measure/changes
package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"meridian/internal/compat"
)

type opened struct {
	ID       string    `json:"dispute_id"`
	Cents    int64     `json:"amount_cents"`
	Currency string    `json:"currency"`
	Due      time.Time `json:"evidence_due_at"`
	How      string    `json:"how"`
}

// line is what a reader makes of an event. If it differs from truth, the reader is wrong.
func (o opened) line() string {
	verdict := "the merchant keeps it"
	if o.How == "lost" {
		verdict = "the cardholder gets it"
	}
	return fmt.Sprintf("%s %d %s until %s, %s", o.ID, o.Cents, o.Currency, o.Due.UTC().Format("2 Jan 15:04"), verdict)
}

const was = `{"dispute_id":"D-17","amount_cents":4250,"currency":"USD","evidence_due_at":"2027-03-08T09:00:00Z","how":"lost"}`

func readOld(data string) (string, error) {
	var o opened
	err := json.Unmarshal([]byte(data), &o)
	return o.line(), err
}

// read makes a reader that knows only the form T.
func read[T any](to func(T) opened) func(string) (string, error) {
	return func(data string) (string, error) {
		var t T
		err := json.Unmarshal([]byte(data), &t)
		return to(t).line(), err
	}
}

func main() {
	truth, err := readOld(was)
	check(err)
	same := readOld
	swap := func(old, new string) string {
		if !strings.Contains(was, old) {
			panic(old)
		}
		return strings.Replace(was, old, new, 1)
	}
	type (
		minor struct {
			opened
			Minor int64 `json:"amount_minor"`
		}
		text struct {
			ID, Amount    string
			Currency, How string
			Due           time.Time `json:"evidence_due_at"`
		}
		nested struct {
			opened
			Amount struct {
				Minor    int64  `json:"minor"`
				Currency string `json:"currency"`
			} `json:"amount"`
		}
	)
	changes := []struct {
		name, today string
		new         func(string) (string, error)
	}{
		{"the fields come in another order", `{"how":"lost","evidence_due_at":"2027-03-08T09:00:00Z","currency":"USD","amount_cents":4250,"dispute_id":"D-17"}`, same},
		{"a field joins", swap(`"how"`, `"round":1,"how"`), same},
		{"a field goes", swap(`,"evidence_due_at":"2027-03-08T09:00:00Z"`, ``), nil},
		{"a field gets another name", swap(`amount_cents`, `amount_minor`), read(func(m minor) opened { m.Cents = m.Minor; return m.opened })},
		{"a number becomes a text", swap(`4250`, `"42.50"`), read(func(text) opened { return opened{} })},
		{"two fields move into an object", swap(`"amount_cents":4250,"currency":"USD"`, `"amount":{"minor":4250,"currency":"USD"}`), read(func(n nested) opened { n.Cents, n.Currency = n.Amount.Minor, n.Amount.Currency; return n.opened })},
		{"a value can be null", swap(`"USD"`, `null`), same},
		{"a time loses its zone", swap(`09:00:00Z`, `09:00:00`), nil},
		{"the unit changes: dollars, not cents", swap(`4250`, `42`), read(func(o opened) opened { o.Cents *= 100; return o })},
		{"there's a new word: expired", swap(`"lost"`, `"expired"`), same},
	}
	fmt.Printf("%-38s %-16s %-16s %s\n", "", "old reader", "new reader", "")
	fmt.Printf("%-38s %-16s %-16s %s\n\n", "the change", "gets a new one", "gets an old one", "compat.Losses")
	for _, c := range changes {
		fmt.Printf("%-38s %-16s ", c.name, judge(readOld, c.today, truth))
		if c.new == nil {
			fmt.Printf("%-16s ", "-")
		} else if strings.HasPrefix(c.name, "a number becomes") {
			// The new form wants a text, and gets a number.
			var t struct {
				Amount string `json:"amount_cents"`
			}
			if json.Unmarshal([]byte(was), &t) != nil {
				fmt.Printf("%-16s ", "error")
			} else {
				fmt.Printf("%-16s ", "WRONG, no error")
			}
		} else {
			fmt.Printf("%-16s ", judge(c.new, was, truth))
		}
		lost, err := compat.Losses([]byte(was), []byte(c.today))
		check(err)
		if len(lost) == 0 {
			fmt.Println("-")
		} else {
			fmt.Println("found")
		}
	}
	fmt.Println("\ntruth:", truth)
}

func judge(read func(string) (string, error), data, truth string) string {
	got, err := read(data)
	switch {
	case err != nil:
		return "error"
	case got != truth:
		return "WRONG, no error"
	default:
		return "fine"
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
