package report

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Lines writes "name: balance" for every account, in alphabetical order.
func Lines(accounts map[string]int) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(accounts)) {
		fmt.Fprintf(&b, "%s: %d\n", name, accounts[name])
	}
	return b.String()
}
