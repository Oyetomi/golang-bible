package group

type Payment struct {
	Day   string
	Cents int
}

// ByDay groups payments by day and keeps their order within each day.
func ByDay(payments []Payment) map[string][]Payment {
	byDay := map[string][]Payment{}
	for _, p := range payments {
		byDay[p.Day] = append(byDay[p.Day], p)
	}
	return byDay
}
