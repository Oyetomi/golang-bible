package audit

import "fmt"

// Text writes any value for the audit log.
func Text(value any) string {
	switch v := value.(type) {
	case nil:
		return "nothing"
	case string:
		return fmt.Sprintf("%q", v)
	case int:
		return fmt.Sprintf("%d cents", v)
	case error:
		return "error: " + v.Error()
	default:
		return fmt.Sprintf("unknown %T", v)
	}
}
