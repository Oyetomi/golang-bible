package check

type FieldError struct{ Field string }

func (e *FieldError) Error() string { return e.Field + " is missing" }

// Check returns an error when the name is missing.
func Check(name string) error {
	var problem *FieldError
	if name == "" {
		problem = &FieldError{Field: "name"}
	}
	return problem
}
