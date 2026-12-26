package disputes

import (
	"errors"
	"time"
)

// ErrAlreadyAccepted refuses whatever comes after the merchant gave up.
var ErrAlreadyAccepted = errors.New("the merchant has already given up this dispute")

// Accept ends the dispute, because the merchant gives up. The cardholder keeps the
// money. It also works after the due moment: whoever gives up is never too late.
func (d *Dispute) Accept(now time.Time) error {
	d.Status = Accepted
	d.ClosedAt = now.UTC()
	return nil
}
