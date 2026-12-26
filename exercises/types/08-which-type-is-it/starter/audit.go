package audit

import "fmt"

// Text writes any value for the audit log.
func Text(value any) string {
	// TODO: treat strings, ints, errors and nil differently.
	return fmt.Sprint(value)
}
