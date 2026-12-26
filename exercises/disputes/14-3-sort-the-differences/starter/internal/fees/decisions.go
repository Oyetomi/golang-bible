package fees

import (
	"strings"
	"time"
)

// A Decision is a difference from the old code that we want to have.
type Decision struct {
	Name string
	By   string // who decided it
	Why  string

	// asOld turns a dispute into the one that the old code took it for. The
	// new rules must then give the old answer, to the cent.
	asOld func(run time.Time, d Dispute) Dispute
}

// Decisions is the whole list. A difference that isn't on it is a mistake until
// somebody has looked at it.
var Decisions = []Decision{
	{
		Name: "only Kestrel pays Kestrel's extra",
		By:   "Farah, finance",
		Why:  "M-10 to M-19 never agreed to it. We stop charging it and pay it back.",
		asOld: func(_ time.Time, d Dispute) Dispute {
			if strings.HasPrefix(d.MerchantID, "M-1") {
				d.MerchantID = "M-1"
			}
			return d
		},
	},
	{
		Name: "December is when the dispute was opened",
		By:   "Farah, finance",
		Why:  "The price list says so. The old code took the month of the run, a day later.",
		asOld: func(run time.Time, d Dispute) Dispute {
			d.OpenedAt = run
			return d
		},
	},
	{
		Name: "0.35% is worked out in whole numbers",
		By:   "Farah, finance",
		Why:  "For some round amounts the float64 came out a hair too low, and rounding down made that 5 cents.",
		asOld: func(_ time.Time, d Dispute) Dispute {
			if exact := d.AmountCents * 35 / 10_000; int64(float64(d.AmountCents)*0.35/100) < exact {
				d.AmountCents--
			}
			return d
		},
	},
}

// Explain names the decision behind a difference. It returns "" when no
// decision leads to exactly the old answer.
func Explain(diff Difference) string {
	all := diff.Dispute
	for _, decision := range Decisions {
		if Fee(decision.asOld(diff.Run, diff.Dispute), diff.Nth) == diff.Old {
			return decision.Name
		}
		all = decision.asOld(diff.Run, all)
	}
	if Fee(all, diff.Nth) == diff.Old {
		return "more than one decision"
	}
	return ""
}
