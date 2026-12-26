package main

var reasons = map[string]string{
	"31": "goods_not_received",
	"33": "goods_not_received",
	"35": "not_as_described",
	"52": "duplicate",
}

// report counts what became of the disputes, by reason.
func report(all []Notice) map[string]int {
	reason := map[string]string{}
	count := map[string]int{}
	for _, n := range all {
		switch n.St {
		case "CHARGEBACK":
			reason[n.CaseRef] = reasons[n.RsnCd]
		case "CLOSED":
			switch n.Decision {
			case "ACQ":
				count[reason[n.CaseRef]+" won"]++
			case "ISS":
				count[reason[n.CaseRef]+" lost"]++
			case "WDR":
				count[reason[n.CaseRef]+" withdrawn"]++
			}
		}
	}
	return count
}
