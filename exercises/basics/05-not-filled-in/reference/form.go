package form

// Untouched reports whether every field still has its zero value.
func Untouched(name string, age int, newsletter bool) bool {
	return name == "" && age == 0 && !newsletter
}
