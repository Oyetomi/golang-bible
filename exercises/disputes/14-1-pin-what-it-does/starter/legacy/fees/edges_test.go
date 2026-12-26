package fees

import "time"

// A Night is one run of ChargeNight.
type Night struct {
	Run  time.Time // when cron starts it: 00:30, for the disputes of the day before
	Rows []Row
}

// edges returns nights that we made up while reading ChargeNight. For each of
// its conditions there is a dispute on both sides.
func edges() []Night {
	// TODO: there is one dispute so far, and it meets hardly any condition.
	return []Night{{
		Run: time.Date(2027, time.March, 2, 0, 30, 0, 0, time.UTC),
		Rows: []Row{
			{ID: "D-17", Merchant: "M-4", Cents: 4250, Reason: "goods_not_received", Opened: time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC), Round: 1},
		},
	}}
}
