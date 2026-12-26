package check

type FieldError struct{ Field string }

func (e *FieldError) Error() string { return e.Field + " is missing" }

// Check returns an error when the name is missing.
func Check(name string) error {
	if name == "" {
		return &FieldError{Field: "name"}
	}
	return nil
}
