package fees

import (
	"bufio"
	"fmt"
	"io"
	"time"
)

// RunNight is what the nightly job calls. It works out the fees of one night
// and writes the file that billing books.
func RunNight(n Night, out io.Writer) error {
	fees, err := Rules{}.Fees(n)
	if err != nil {
		return err
	}
	file := bufio.NewWriter(out)
	fmt.Fprintf(file, "H;%s;%d\n", n.Run.Format(time.DateOnly), len(n.Disputes))
	var total int64
	for i, d := range n.Disputes {
		if fees[i] == 0 {
			continue // a dispute that costs nothing has no line
		}
		fmt.Fprintf(file, "%s;%s;%d\n", d.ID, d.MerchantID, fees[i])
		total += fees[i]
	}
	fmt.Fprintf(file, "T;%d\n", total)
	return file.Flush() // returns the first error of all the writes above
}
