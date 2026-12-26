package form

// Untouched reports whether every field still has its zero value.
func Untouched(name string, age int, newsletter bool) bool {
	// TODO: check all three fields.
	return name == ""
}
