// Probe prints what the old code charges for three sets of nights, one line for
// each set. Notice runs it with small changes in the old code.
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"log"
	"time"

	old "meridian/legacy/fees"
	"meridian/measure/traffic"
)

func main() {
	real := made(traffic.Nights(time.Date(2027, time.March, 8, 0, 0, 0, 0, time.UTC), 3))
	year := made(traffic.Nights(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), 365))
	for _, nights := range [][]old.Night{real, old.Edges(), year} {
		sum := sha256.New()
		for _, n := range nights {
			old.Now = func() time.Time { return n.Run }
			clear(old.Count)
			var file bytes.Buffer
			if err := old.ChargeNight(n.Rows, &file); err != nil {
				log.Fatal(err)
			}
			sum.Write(file.Bytes())
		}
		fmt.Printf("%x\n", sum.Sum(nil))
	}
}

func made(nights []traffic.Night) (all []old.Night) {
	for _, m := range nights {
		n := old.Night{Run: m.Run}
		for _, d := range m.Disputes {
			n.Rows = append(n.Rows, old.Row(d))
		}
		all = append(all, n)
	}
	return all
}
