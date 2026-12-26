package storetest

import (
	"fmt"
	"testing"

	"meridian/internal/disputes"
)

// Crowd lets 50 people give an early credit of 5.00, all for one dispute about 42.50.
// Eight of them fit.
//
// TODO: this is a draft. It passes for memstore and for pgstore. It would also pass
// for a store that breaks the rule on the first busy morning.
func Crowd(t testing.TB, s disputes.Store) {
	t.Helper()
	const people, each = 50, 500
	d := add(t, s, NewDispute(t))
	number := func(i int) disputes.CreditID { return disputes.CreditID(fmt.Sprintf("F-%d", 301+i)) }

	for i := range people {
		_, _ = s.Update(limit(t), staff, d.ID(), gives(t, number(i), each, opened))
	}

	var sum int64
	for _, c := range get(t, s, d.ID()).EarlyCredits() {
		sum += c.Amount().Minor()
	}
	if disputed := d.Amount().Minor(); sum > disputed {
		t.Errorf("the credits that were kept add up to %d, and the dispute is about %d", sum, disputed)
	}
}
