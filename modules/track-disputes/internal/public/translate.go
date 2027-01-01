package public

import "meridian/internal/messaging/contracts"

// Opened says for the outside that a merchant has to answer.
func Opened(e contracts.DisputeOpened) DisputeOpenedV1 {
	return DisputeOpenedV1{
		DisputeID: e.DisputeID, MerchantID: e.MerchantID, Round: 1,
		AmountCents: e.AmountCents, Currency: e.Currency, AnswerBefore: e.EvidenceDueAt,
	}
}

// OpenedAgain says the same about a second round. For the outside, it's the same event.
func OpenedAgain(e contracts.SecondRoundOpened) DisputeOpenedV1 {
	return DisputeOpenedV1{
		DisputeID: e.DisputeID, MerchantID: e.MerchantID, Round: 2,
		AmountCents: e.AmountCents, Currency: e.Currency, AnswerBefore: e.EvidenceDueAt,
	}
}

// Decided says that the card network has decided.
func Decided(e contracts.DisputeDecided) DisputeClosedV1 {
	how := "lost"
	if e.Won {
		how = "won"
	}
	return closed(e.DisputeID, e.MerchantID, e.Round, e.Won, how)
}

// Accepted says that the merchant has given up.
func Accepted(e contracts.DisputeAccepted) DisputeClosedV1 {
	return closed(e.DisputeID, e.MerchantID, e.Round, false, "accepted")
}

func closed(dispute, merchant string, round int, keeps bool, how string) DisputeClosedV1 {
	return DisputeClosedV1{
		DisputeID: dispute, MerchantID: merchant,
		// Our own events name the round only since this week. In older ones it's 0, and
		// that must not get out. Nearly all of them were about a first round.
		Round:              max(round, 1),
		MerchantKeepsMoney: keeps, How: how,
	}
}
