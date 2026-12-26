package main

import "log"

// book says what moves in the merchant's account.
func book(n Notice) string {
	switch n.St {
	case "CHARGEBACK":
		amount, err := n.amount()
		if err != nil {
			log.Fatal(err)
		}
		return n.CaseRef + ": hold " + amount + " of " + n.Acceptor
	case "CLOSED":
		switch n.Decision {
		case "ISS":
			return n.CaseRef + ": take the hold"
		case "ACQ", "WDR":
			return n.CaseRef + ": release the hold"
		}
	}
	return "nothing"
}
