package rulebook

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Check looks for mistakes that a compiler can't see, and names all of them. It can't
// tell that a 20 should have been a 21. For that there are examples, in the tests.
func (b Book) Check() error {
	var all []error
	bad := func(format string, args ...any) { all = append(all, fmt.Errorf(format, args...)) }
	if len(b) == 0 {
		bad("the book is empty")
	}
	for i, e := range b {
		if year, month, day := e.From.In(networkTime).Date(); !e.From.Equal(startOfDay(year, month, day)) {
			bad("edition %s begins at %v, which isn't the start of a day for the network", e.Name(), e.From)
		}
		if i > 0 {
			if !e.From.After(b[i-1].From) {
				bad("edition %s stands after %s and doesn't begin after it", e.Name(), b[i-1].Name())
			}
			for _, reason := range slices.Sorted(maps.Keys(b[i-1].Rules)) {
				if _, found := e.Rules[reason]; !found {
					bad("edition %s says nothing about %s", e.Name(), reason)
				}
			}
		}
		if len(e.Rules) == 0 {
			bad("edition %s has no rules", e.Name())
		}
		for _, reason := range slices.Sorted(maps.Keys(e.Rules)) {
			r, where := e.Rules[reason], e.Name()+", "+reason
			if r.Days < 1 || r.Days > mostDays {
				bad("%s: %d days can't be right", where, r.Days)
			}
			if r.SecondRoundDays < 0 || r.SecondRoundDays > r.Days {
				bad("%s: %d days for a second round can't be right after %d for the first", where, r.SecondRoundDays, r.Days)
			}
			if len(r.Evidence) == 0 || slices.ContainsFunc(r.Evidence, func(text string) bool { return strings.TrimSpace(text) == "" }) {
				bad("%s doesn't say which evidence the network wants", where)
			}
		}
	}
	return errors.Join(all...)
}

// mostDays is more than the network has ever given. It's there for a 200 that should
// have been a 20.
const mostDays = 60
