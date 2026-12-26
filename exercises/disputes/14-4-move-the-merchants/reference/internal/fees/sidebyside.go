package fees

import (
	"fmt"
	"slices"
	"time"
)

// SideBySide asks both calculators about the same night. The caller gets the
// new answer for the merchants who have moved, and the old one for the others.
type SideBySide struct {
	Old, New Calculator

	// Report hears about each dispute that the two answer differently.
	Report func(Difference)
	// Trouble hears when the new code couldn't answer at all.
	Trouble func(error)

	// Share is how many percent of the merchants get the new answer.
	Share int
}

// A Difference is one dispute with two answers.
type Difference struct {
	Run      time.Time // the night's run
	Dispute  Dispute
	Nth      int   // the merchant's first dispute of the night is 1
	Old, New int64 // cents
}

// Fees implements Calculator.
func (s SideBySide) Fees(n Night) ([]int64, error) {
	fees, err := s.Old.Fees(n)
	if err != nil {
		return nil, err
	}
	fresh, err := s.tryNew(n)
	if err != nil {
		s.Trouble(err)
		return fees, nil
	}
	for i, d := range n.Disputes {
		if fresh[i] != fees[i] {
			s.Report(Difference{Run: n.Run, Dispute: d, Nth: n.Nth(i), Old: fees[i], New: fresh[i]})
		}
		if moved(d.MerchantID, s.Share) {
			fees[i] = fresh[i]
		}
	}
	return fees, nil
}

// tryNew asks the new code. Nothing that goes wrong in there gets past here.
func (s SideBySide) tryNew(n Night) (fees []int64, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the new code panicked: %v", p)
		}
	}()
	n.Disputes = slices.Clone(n.Disputes) // so it can't change what the caller has
	fees, err = s.New.Fees(n)
	if err == nil && len(fees) != len(n.Disputes) {
		err = fmt.Errorf("the new code gave %d fees for %d disputes", len(fees), len(n.Disputes))
	}
	return fees, err
}
