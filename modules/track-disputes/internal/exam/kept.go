package exam

// Kept compares the callers' notes with the disputes that are there at the end.
func Kept(notes []Note, disputes []Dispute) []Breach {
	var found []Breach
	byID, there := map[string]Dispute{}, map[string]int{}
	for _, d := range disputes {
		byID[d.ID] = d
		there[d.Payment]++
	}

	// For each payment: how many disputes have to be there, and how many can.
	least, most := map[string]int{}, map[string]int{}
	for _, n := range notes {
		if n.Asked != Open {
			continue
		}
		if n.Answer == Yes {
			least[n.About]++
		}
		if n.Answer != No {
			most[n.About]++
		}
	}
	for payment, want := range least {
		if there[payment] < want {
			found = append(found, breach(KeepsWord, "we said yes to %d disputes about %s, and %d are there", want, payment, there[payment]))
		}
	}
	for payment, n := range there {
		if n > most[payment] {
			found = append(found, breach(NothingNew, "%d disputes are about %s, and no more than %d can be", n, payment, most[payment]))
		}
	}

	possible := map[Note]bool{} // what may be there: everything that nobody said no to
	for _, n := range notes {
		if n.Answer == No {
			continue
		}
		if n.Answer == Yes && !has(byID[n.About], n) {
			found = append(found, breach(KeepsWord, "we said yes to %q for %s (%s), and it isn't there", n.Asked, n.About, n.Text))
		}
		n.Answer = Unknown // yes and unknown count the same here
		possible[n] = true
	}
	for _, d := range disputes {
		for _, text := range []string{d.FirstEvidence, d.Evidence} {
			if text != "" && !possible[Note{Evidence, d.ID, text, Unknown}] {
				found = append(found, breach(NothingNew, "%s has the evidence %q, and nobody sent that", d.ID, text))
			}
		}
		if d.Status == "accepted" && !possible[Note{GiveUp, d.ID, "", Unknown}] {
			found = append(found, breach(NothingNew, "%s was given up, and nobody asked for that", d.ID))
		}
	}
	return found
}

// has reports whether a dispute shows what a note says.
func has(d Dispute, n Note) bool {
	switch n.Asked {
	case Evidence:
		return d.Evidence == n.Text || d.FirstEvidence == n.Text
	case GiveUp:
		return d.Status == "accepted"
	}
	return true // disputes were counted above, and outcomes are the books' business
}
