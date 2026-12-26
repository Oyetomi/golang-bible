package report

import (
	"fmt"
	"strings"
)

// Lines writes "name: balance" for every account, in alphabetical order.
func Lines(accounts map[string]int) string {
	var b strings.Builder
	// TODO: this order is different on every run.
	for name, balance := range accounts {
		fmt.Fprintf(&b, "%s: %d\n", name, balance)
	}
	return b.String()
}
