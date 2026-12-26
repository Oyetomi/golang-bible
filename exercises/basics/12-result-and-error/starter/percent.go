package percent

import "strconv"

// Parse reads a percentage such as "15%".
func Parse(text string) (int, error) {
	// TODO: require the % sign, check the range, and report every failure.
	n, _ := strconv.Atoi(text)
	return n, nil
}
