// Cost measures what the checks and the copies of chapter 8 take: each alone, and as
// a part of one request, beside the program of chapter 5.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

func main() {
	log.SetFlags(0)
	before := flag.String("before", "", "the folder with the program of chapter 5")
	runs := flag.Int("runs", 9, "how often everything is measured")
	flag.Parse()
	alone(*runs)
	requests(*before, *runs)
}

var ( // the compiler may leave out work whose result nobody keeps
	keepDispute disputes.Dispute
	keepRow     disputes.Stored
	keepMoney   money.Money
	keepText    string
	keepStatus  disputes.Status
)

func alone(runs int) {
	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	details := disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}
	d, err := disputes.Open(details, opened)
	check(err)
	row := d.Stored()
	row.ID, row.Version = "D-17", 1
	d, err = disputes.Restore(row)
	check(err)
	all := []*disputes.Dispute{&d, new(d)} // so that the compiler can't know which one is copied

	fmt.Printf("a Dispute has %d bytes, and a money.Money has %d\n\n", unsafe.Sizeof(d), unsafe.Sizeof(keepMoney))
	fmt.Printf("alone, median of %d runs (range), in nanoseconds\n", runs)
	for _, b := range []struct {
		what string
		do   func(i int)
	}{
		{"copy a dispute", func(i int) { keepDispute = *all[i&1] }},
		{"read one field: d.Status()", func(i int) { keepStatus = all[i&1].Status() }},
		{"money.New", func(int) { keepMoney, _ = money.New(4250, "USD") }},
		{"print an amount: String", func(int) { keepText = keepMoney.String() }},
		{"disputes.Open", func(int) { keepDispute, _ = disputes.Open(details, opened) }},
		{"d.Stored()", func(i int) { keepRow = all[i&1].Stored() }},
		{"disputes.Restore", func(int) { keepDispute, _ = disputes.Restore(row) }},
	} {
		var took []float64
		var allocs int64
		for range runs {
			r := testing.Benchmark(func(bb *testing.B) {
				bb.ReportAllocs()
				i := 0
				for bb.Loop() {
					b.do(i)
					i++
				}
			})
			took = append(took, float64(r.T.Nanoseconds())/float64(r.N))
			allocs = r.AllocsPerOp()
		}
		slices.Sort(took)
		fmt.Printf("  %-28s %7.1f  (%.1f to %.1f)  %d allocations\n", b.what, took[len(took)/2], took[0], took[len(took)-1], allocs)
	}
}

// requests runs the two programs in turn, so that whatever else this computer does
// hits both.
func requests(before string, runs int) {
	tmp, err := os.MkdirTemp("", "cost-")
	check(err)
	defer os.RemoveAll(tmp)
	programs := []string{filepath.Join(tmp, "before"), filepath.Join(tmp, "now")}
	for i, dir := range []string{before, "."} {
		cmd := exec.Command("go", "build", "-o", programs[i], "./measure/request")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Fatalf("%s", out)
		}
	}
	took := []map[string][]float64{{}, {}}
	for run := range runs + 1 {
		for i := range programs {
			i := (i + run) % 2 // each goes first as often as the other
			out, err := exec.Command(programs[i]).Output()
			check(err)
			for line := range strings.Lines(string(out)) {
				f := strings.Fields(line)
				ns, err := strconv.ParseFloat(f[2], 64)
				check(err)
				if run > 0 { // the first round doesn't count
					took[i][f[0]+" "+f[1]] = append(took[i][f[0]+" "+f[1]], ns/1000)
				}
			}
		}
	}
	fmt.Printf("\none request, median of %d runs (range), in microseconds\n", runs)
	var text bytes.Buffer
	for _, what := range []string{"memory open", "memory read", "postgres open", "postgres read"} {
		fmt.Fprintf(&text, "  %-14s", what)
		for i, name := range []string{"chapter 5", "chapter 8"} {
			t := took[i][what]
			slices.Sort(t)
			fmt.Fprintf(&text, "  %s %6.1f (%.1f to %.1f)", name, t[len(t)/2], t[0], t[len(t)-1])
		}
		fmt.Fprintln(&text)
	}
	fmt.Print(text.String())
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
