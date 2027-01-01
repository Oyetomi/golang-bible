package public

import "meridian/internal/messaging/contracts"

// Expired says that a round is over because the merchant never answered. For the outside
// it's a new word in an old event, and nobody there has to change anything.
func Expired(e contracts.DisputeExpired) DisputeClosedV1 {
	return DisputeClosedV1{DisputeID: e.DisputeID, MerchantID: e.MerchantID, Round: e.Round, How: "expired"}
}
