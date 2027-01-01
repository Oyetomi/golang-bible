package exam

// Kept compares the callers' notes with the disputes that are there at the end.
func Kept(notes []Note, disputes []Dispute) []Breach {
	yes := 0
	for _, n := range notes {
		if n.Asked == Open && n.Answer == Yes {
			yes++
		}
	}
	if len(disputes) < yes {
		return []Breach{breach(KeepsWord, "%d disputes were opened, and %d are there", yes, len(disputes))}
	}
	return nil
}
