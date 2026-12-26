package fee

const monthsPerYear = 12

// YearlyFee returns what a customer pays in a year, in cents.
func YearlyFee(monthlyCents, freeMonths int) int {
	return monthlyCents * (monthsPerYear - freeMonths)
}
