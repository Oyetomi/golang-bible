package rulebook

import (
	"errors"
	"fmt"
)

// Check looks for mistakes that a compiler can't see, and names all of them. It can't
// tell that a 20 should have been a 21. For that there are examples, in the tests.
func (b Book) Check() error {
	var all []error
	bad := func(format string, args ...any) { all = append(all, fmt.Errorf(format, args...)) }
	for _, e := range b {
		for reason, r := range e.Rules {
			if r.Days == 0 { // a draft: somebody forgot the days once
				bad("%s, %s: 0 days can't be right", e.Name(), reason)
			}
		}
	}
	return errors.Join(all...)
}
