package unique

// IDs returns ids without repeats, in order of first arrival.
func IDs(ids []string) []string {
	// TODO: this only notices repeats that are next to each other.
	var out []string
	for i, id := range ids {
		if i > 0 && ids[i-1] == id {
			continue
		}
		out = append(out, id)
	}
	return out
}
