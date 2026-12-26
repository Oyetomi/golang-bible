package goal

// Days returns how many days of saving it takes to reach goalCents.
func Days(goalCents, perDayCents int) int {
	// TODO: loop until enough is saved, with a 100 cent bonus every seventh day.
	return goalCents / 100
}
