// Hundred measures what a hundred more tests cost in each layer. Each of them does
// the same: it opens a dispute, and looks at it again.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"meridian/measure/internal/plant"
)

const runs = 5

var hundreds = []struct{ layer, dir, test string }{
	{"rules", "internal/disputes", `package disputes_test

import (
	"strconv"
	"testing"
	"time"

	"meridian/internal/disputes"
)

func TestHundred(t *testing.T) {
	for i := range 100 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
			d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"}, now)
			if err != nil || d.Status != disputes.NeedsEvidence {
				t.Error(d, err)
			}
		})
	}
}
`},
	{"web", "internal/disputes/httpapi", `package httpapi_test

import (
	"strconv"
	"testing"
)

func TestHundred(t *testing.T) {
	for i := range 100 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			d := newDesk()
			opened, read := call(d, "POST", "/disputes", newDispute), call(d, "GET", "/disputes/D-1", "")
			if opened.status != 201 || read.status != 200 {
				t.Error(opened, read)
			}
		})
	}
}
`},
	{"repository", "internal/disputes/pgstore", `package pgstore_test

import (
	"strconv"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

func TestHundred(t *testing.T) {
	for i := range 100 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			pool := pgtest.Pool(t)
			if err := pgstore.Migrate(t.Context(), pool); err != nil {
				t.Fatal(err)
			}
			store, caller := pgstore.New(pool), disputes.Caller{Staff: true}
			d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if d, err = store.Add(t.Context(), d); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Get(t.Context(), caller, d.ID); err != nil {
				t.Error(err)
			}
		})
	}
}
`},
	{"component", "cmd/disputesd", `package main

import (
	"strconv"
	"testing"
)

func TestHundred(t *testing.T) {
	for i := range 100 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			s := startService(t)
			s.read(t, s.open(t).ID)
		})
	}
}
`},
	{"end-to-end", "cmd/disputesd", `package main

import (
	"strconv"
	"testing"

	"meridian/api"
	"meridian/internal/pgtest"
)

func TestHundred(t *testing.T) {
	for i := range 100 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			p := begin(t, "DATABASE_URL="+pgtest.URL(t), "DISPUTES_TOKENS="+staffEntry)
			staff := caller(t, p.url, staffToken, nil)
			opened, err := staff.OpenDisputeWithResponse(t.Context(), api.NewDispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"})
			if err != nil || opened.JSON201 == nil {
				t.Fatal(opened, err)
			}
			read, err := staff.GetDisputeWithResponse(t.Context(), opened.JSON201.ID)
			if err != nil || read.JSON200 == nil {
				t.Error(read, err)
			}
		})
	}
}
`},
}

func main() {
	log.SetFlags(0)
	fmt.Printf("%d runs of each, after one that doesn't count; the median and the range\n\n", runs)
	fmt.Printf("%-12s %-32s %s\n", "layer", "100 tests, one at a time", "100 tests in parallel")
	for _, h := range hundreds {
		fmt.Printf("%-12s %-32s %s\n", h.layer, measure(h.dir, h.test, "-test.parallel=1"), measure(h.dir, h.test))
	}
}

func measure(dir, test string, flags ...string) string {
	root, err := plant.Fresh()
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(root)
	if err := os.WriteFile(filepath.Join(root, dir, "hundred_test.go"), []byte(test), 0o644); err != nil {
		log.Fatal(err)
	}
	build := exec.Command("go", "test", "-c", "-o", "hundred.test", "./"+dir)
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		log.Fatalf("%v\n%s", err, out)
	}
	var took []time.Duration
	for i := range runs + 1 {
		cmd := exec.Command(filepath.Join(root, "hundred.test"), append([]string{"-test.run=^TestHundred$"}, flags...)...)
		cmd.Dir = filepath.Join(root, dir)
		start := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Fatalf("%v\n%s", err, out)
		}
		if i > 0 { // the first start of a new program takes longer
			took = append(took, time.Since(start))
		}
	}
	slices.Sort(took)
	return fmt.Sprintf("%.2f s (%.2f to %.2f)", took[runs/2].Seconds(), took[0].Seconds(), took[runs-1].Seconds())
}
