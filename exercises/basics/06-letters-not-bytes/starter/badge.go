package badge

// Initial returns the first letter of a name, or "" for an empty name.
func Initial(name string) string {
	// TODO: name[:1] is the first byte, which can be half a letter.
	if name == "" {
		return ""
	}
	return name[:1]
}

// Length returns how many letters a name has.
func Length(name string) int {
	// TODO: len counts bytes.
	return len(name)
}
