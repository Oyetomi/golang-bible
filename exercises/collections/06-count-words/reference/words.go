package words

import "strings"

// Count returns how often each word appears. Capital letters don't matter.
func Count(message string) map[string]int {
	counts := map[string]int{}
	for _, word := range strings.Fields(strings.ToLower(message)) {
		counts[word]++
	}
	return counts
}
