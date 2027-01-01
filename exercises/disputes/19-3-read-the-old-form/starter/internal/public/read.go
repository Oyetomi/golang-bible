package public

import (
	"encoding/json"
	"fmt"

	"meridian/internal/messaging"
)

// ReadOpened reads a DisputeOpened in any form that we've ever sent, and returns it in
// the newest one. So everything behind it has to know only one form.
func ReadOpened(m messaging.Message) (DisputeOpenedV2, error) {
	// The draft takes every message for one of the newest form.
	var e DisputeOpenedV2
	if err := json.Unmarshal(m.Data, &e); err != nil {
		return DisputeOpenedV2{}, messaging.Malformed(fmt.Errorf("%s %s: %w", m.Subject, m.ID, err))
	}
	return e, nil
}

// Lift turns the first form into the second one.
func Lift(old DisputeOpenedV1) DisputeOpenedV2 {
	return DisputeOpenedV2{DisputeID: old.DisputeID, MerchantID: old.MerchantID} // TODO: and the rest?
}
