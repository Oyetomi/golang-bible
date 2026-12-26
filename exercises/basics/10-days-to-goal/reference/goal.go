package goal

// Days returns how many days of saving it takes to reach goalCents.
func Days(goalCents, perDayCents int) int {
	if perDayCents <= 0 {
		return 0
	}
	day := 0
	for saved := 0; saved < goalCents; {
		day++
		saved += perDayCents
		if day%7 == 0 {
			saved += 100
		}
	}
	return day
}
