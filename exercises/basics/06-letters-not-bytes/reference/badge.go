package badge

import "unicode/utf8"

// Initial returns the first letter of a name, or "" for an empty name.
func Initial(name string) string {
	for _, r := range name {
		return string(r)
	}
	return ""
}

// Length returns how many letters a name has.
func Length(name string) int {
	return utf8.RuneCountInString(name)
}
