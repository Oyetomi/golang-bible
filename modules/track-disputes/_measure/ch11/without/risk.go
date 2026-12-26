package main

// risk counts, for each merchant, how often goods didn't arrive.
func risk(all []Notice) map[string]int {
	count := map[string]int{}
	for _, n := range all {
		if n.St == "CHARGEBACK" && (n.RsnCd == "31" || n.RsnCd == "33") {
			count[n.Acceptor]++
		}
	}
	return count
}
