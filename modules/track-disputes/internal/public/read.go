package public

import (
	"encoding/json"
	"errors"
	"fmt"

	"meridian/internal/messaging"
)

// ReadOpened reads a DisputeOpened in any form that we've ever sent, and returns it in
// the newest one. So everything behind it has to know only one form.
func ReadOpened(m messaging.Message) (DisputeOpenedV2, error) {
	var e DisputeOpenedV2
	switch m.Subject {
	case messaging.EventSubject(DisputeOpenedV2{}):
		if err := json.Unmarshal(m.Data, &e); err != nil {
			return DisputeOpenedV2{}, messaging.Malformed(fmt.Errorf("%s %s: %w", m.Subject, m.ID, err))
		}
	case messaging.EventSubject(DisputeOpenedV1{}):
		var old DisputeOpenedV1
		if err := json.Unmarshal(m.Data, &old); err != nil {
			return DisputeOpenedV2{}, messaging.Malformed(fmt.Errorf("%s %s: %w", m.Subject, m.ID, err))
		}
		e = Lift(old)
	default:
		// A form that's newer than this program, or no DisputeOpened at all. Guessing
		// would be worse than waiting for a program that knows it.
		return DisputeOpenedV2{}, messaging.Malformed(fmt.Errorf("%s %s: this program doesn't know that form", m.Subject, m.ID))
	}
	// JSON doesn't complain about a field that's missing. It leaves a zero, and no
	// dispute is about 0.00.
	if e.DisputeID == "" || e.Amount.Minor <= 0 || e.Amount.Currency == "" {
		return DisputeOpenedV2{}, messaging.Malformed(fmt.Errorf("%s %s: %w", m.Subject, m.ID, errIncomplete))
	}
	return e, nil
}

var errIncomplete = errors.New("the dispute or its amount is missing")

// Lift turns the first form into the second one.
func Lift(old DisputeOpenedV1) DisputeOpenedV2 {
	return DisputeOpenedV2{
		DisputeID: old.DisputeID, MerchantID: old.MerchantID, Round: old.Round,
		// V1 said cents, and always sent the smallest unit. So only the name was wrong.
		Amount:       Money{Minor: old.AmountCents, Currency: old.Currency},
		AnswerBefore: old.AnswerBefore,
	}
}
