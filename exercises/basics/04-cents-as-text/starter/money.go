package money

import "fmt"

// Format writes an amount in cents the way a receipt shows it.
func Format(cents int) string {
	// TODO: always show two digits after the point, and put a minus before the $.
	return fmt.Sprintf("$%d.%d", cents/100, cents%100)
}
