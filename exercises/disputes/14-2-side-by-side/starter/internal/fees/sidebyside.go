package fees

import "time"

// SideBySide asks both calculators about the same night. The caller gets the
// old answer, and can't tell that anybody else was asked.
type SideBySide struct {
	Old, New Calculator

	// Report hears about each dispute that the two answer differently.
	Report func(Difference)
	// Trouble hears when the new code couldn't answer at all.
	Trouble func(error)

	// Share is how many percent of the merchants get the new answer. It has no
	// effect yet; that's a later step.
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
	// TODO: ask New as well, compare, and report. Whatever New does, the
	// caller must get the old answer.
	return s.Old.Fees(n)
}
