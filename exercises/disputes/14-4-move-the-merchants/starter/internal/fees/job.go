package fees

import (
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
)

// RunNight is what the nightly job calls. FEES_SHARE is how many percent of the
// merchants pay by the new rules: 0 is nobody, 100 is everybody.
func RunNight(n Night, out io.Writer) error {
	setting := os.Getenv("FEES_SHARE")
	share, err := strconv.Atoi(setting)
	if err != nil || share < 0 || share > 100 {
		// Guessing would charge somebody the wrong fee. Stopping charges nobody.
		return fmt.Errorf("FEES_SHARE is %q; it has to be a whole number from 0 to 100", setting)
	}
	return ChargeNight(n, SideBySide{
		Old: Old{}, New: Rules{}, Share: share,
		Report: func(d Difference) {
			log.Printf("fees: %s of %s: old %d, new %d: %s", d.Dispute.ID, d.Dispute.MerchantID, d.Old, d.New, reason(d))
		},
		Trouble: func(err error) { log.Printf("fees: old answers for everybody tonight: %v", err) },
	}, out)
}

func reason(d Difference) string {
	if why := Explain(d); why != "" {
		return why
	}
	return "NOBODY HAS DECIDED THIS"
}
