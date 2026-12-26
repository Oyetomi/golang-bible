package storetest

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"meridian/internal/disputes"
)

// Crowd lets 50 people give an early credit of 5.00 at the same moment, all for one
// dispute about 42.50. Eight of them fit. The store has to keep those eight, say yes to
// the people who gave them, and tell everybody else that it's too much.
func Crowd(t testing.TB, s disputes.Store) {
	t.Helper()
	const people, each = 50, 500
	d := add(t, s, NewDispute(t))
	number := func(i int) disputes.CreditID { return disputes.CreditID(fmt.Sprintf("F-%d", 301+i)) }

	answers := make([]error, people)
	var crowd sync.WaitGroup
	for i := range people {
		crowd.Go(func() {
			_, answers[i] = s.Update(limit(t), staff, d.ID(), gives(t, number(i), each, opened))
		})
	}
	crowd.Wait()

	var yes, kept []disputes.CreditID
	for i, err := range answers {
		if err == nil {
			yes = append(yes, number(i))
		} else if !errors.Is(err, disputes.ErrTooMuch) {
			t.Errorf("the credit %s got the error %v; want none, or ErrTooMuch", number(i), err)
		}
	}
	var sum int64
	for _, c := range get(t, s, d.ID()).EarlyCredits() {
		kept = append(kept, c.ID())
		sum += c.Amount().Minor()
	}
	disputed := d.Amount().Minor()
	if sum > disputed {
		t.Errorf("the credits that were kept add up to %d, and the dispute is about %d", sum, disputed)
	}
	if fit := int(disputed / each); len(yes) != fit {
		t.Errorf("%d people were told that their credit of %d is given; want %d, because that many fit into %d", len(yes), each, fit, disputed)
	}
	slices.Sort(yes)
	slices.Sort(kept)
	if !slices.Equal(yes, kept) {
		t.Errorf("the people with these credits heard yes: %v\nand the store has kept these: %v", yes, kept)
	}
}
