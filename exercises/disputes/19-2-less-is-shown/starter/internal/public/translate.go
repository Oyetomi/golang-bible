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
	return DisputeOpenedV1{} // TODO
}

// Decided says that the card network has decided.
func Decided(e contracts.DisputeDecided) DisputeClosedV1 {
	// The draft passes on what it gets, also when an old event has no round in it.
	return DisputeClosedV1{DisputeID: e.DisputeID, MerchantID: e.MerchantID, Round: e.Round, MerchantKeepsMoney: e.Won}
}

// Accepted says that the merchant has given up.
func Accepted(e contracts.DisputeAccepted) DisputeClosedV1 {
	return DisputeClosedV1{} // TODO
}
