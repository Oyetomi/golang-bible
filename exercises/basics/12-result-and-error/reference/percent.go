package percent

import (
	"fmt"
	"strconv"
	"strings"
)

// Parse reads a percentage such as "15%".
func Parse(text string) (int, error) {
	digits, ok := strings.CutSuffix(text, "%")
	if !ok {
		return 0, fmt.Errorf("percentage %q must end in %%", text)
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, fmt.Errorf("percentage %q: %w", text, err)
	}
	if n < 0 || n > 100 {
		return 0, fmt.Errorf("percentage %q must be between 0%% and 100%%", text)
	}
	return n, nil
}
