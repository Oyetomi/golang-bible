package fees

import (
	"bufio"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"strconv"
	"time"
)

// RunNight is what the nightly job calls. It works out the fees of one night
// and writes the file that billing books.
//
// FEES_SHARE is how many percent of the merchants have moved to the new rules.
// The old code charges the others.
func RunNight(n Night, out io.Writer) error {
	setting := os.Getenv("FEES_SHARE")
	share, err := strconv.Atoi(setting)
	if err != nil || share < 0 || share > 100 {
		return fmt.Errorf("FEES_SHARE is %q; it has to be a whole number from 0 to 100", setting)
	}
	fees, err := Rules{}.Fees(n)
	if err != nil {
		return err
	}
	file := bufio.NewWriter(out)
	fmt.Fprintf(file, "H;%s;%d\n", n.Run.Format(time.DateOnly), len(n.Disputes))
	var total int64
	for i, d := range n.Disputes {
		if !moved(d.MerchantID, share) {
			continue // the old code writes this line
		}
		if fees[i] == 0 {
			continue // a dispute that costs nothing has no line
		}
		fmt.Fprintf(file, "%s;%s;%d\n", d.ID, d.MerchantID, fees[i])
		total += fees[i]
	}
	fmt.Fprintf(file, "T;%d\n", total)
	return file.Flush() // returns the first error of all the writes above
}

// moved says whether a merchant pays by the new rules when share percent of the
// merchants do.
func moved(merchantID string, share int) bool {
	h := fnv.New32a()
	h.Write([]byte(merchantID))
	return int(h.Sum32()%100) < share
}
