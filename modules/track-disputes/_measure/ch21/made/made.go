// Package made invents a year of events for the measuring programs. Nothing in it is
// real, and it's the same on every run.
package made

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"meridian/internal/archive"
	"meridian/internal/messaging/contracts"
)

// Year is when the first dispute is opened. Disputes come at an even pace for a year.
var Year = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

// brief is what the events say that have nothing else to tell.
type brief struct {
	DisputeID  string `json:"dispute_id"`
	MerchantID string `json:"merchant_id"`
}

// Events invents at least n events and returns the first n of them, in the order in
// which they happened.
//
// A merchant answers in 70 of 100 disputes, half of the time on the last day. 15 accept,
// and for 15 the time runs out. An answer wins in 50 of 100 cases, and in 35 when it
// comes on the last day. 12 of 100 wins are opened again. One dispute in ten gets an
// early credit.
func Events(n int) []archive.Record {
	disputes := n * 100 / 278 // each has 2.8 events, more or less
	records := make([]archive.Record, 0, n+n/10)
	for i := range disputes {
		records = append(records, story(i, Year.Add(time.Duration(i)*(365*day/time.Duration(disputes))))...)
	}
	slices.SortStableFunc(records, func(a, b archive.Record) int { return a.Time.Compare(b.Time) })
	if len(records) < n {
		panic(fmt.Sprintf("only %d events", len(records)))
	}
	return records[:n]
}

func story(n int, now time.Time) []archive.Record {
	r := rand.New(rand.NewPCG(uint64(n), 21))
	between := func(low, high time.Duration) time.Duration { return low + time.Duration(r.Float64()*float64(high-low)) }
	id, merchant := fmt.Sprintf("D-%d", n+1), fmt.Sprintf("M-%d", 1+r.IntN(3000))
	var records []archive.Record
	then := func(wait time.Duration, name string, content any) {
		now = now.Add(wait).Truncate(time.Microsecond)
		data, err := json.Marshal(content)
		if err != nil {
			panic(err)
		}
		records = append(records, archive.Record{
			ID: newID(r), Subject: "event." + name, About: id, Time: now, KeptAt: now.Add(between(20*time.Millisecond, 2*time.Second)),
			CorrelationID: newID(r), Data: data,
		})
	}
	say := func(wait time.Duration, name string) { then(wait, "disputes."+name, brief{id, merchant}) }

	due := now.Add(7 * day)
	reasons := []string{"goods_not_received", "goods_not_received", "goods_not_received", "not_as_described", "not_as_described", "duplicate", "processing_error"}
	opened := contracts.DisputeOpened{
		DisputeID: id, MerchantID: merchant, PaymentID: fmt.Sprintf("P-%d", 1_000_000+r.IntN(9_000_000)),
		AmountCents: 500 + r.Int64N(50_000), Currency: "USD", Reason: reasons[r.IntN(len(reasons))], EvidenceDueAt: due.Truncate(time.Second),
		Version: 1,
	}
	version := opened.Version
	decided := func(won bool, round int) {
		version++
		then(between(14*day, 40*day), "disputes.dispute_decided", contracts.DisputeDecided{
			DisputeID: id, MerchantID: merchant, AmountCents: opened.AmountCents, Currency: "USD", Round: round, Won: won, Version: version,
		})
	}
	then(0, "disputes.dispute_opened", opened)
	if r.Float64() < 0.1 {
		say(between(0, 6*time.Hour), "early_credit_given")
	}
	for round := 1; ; round++ {
		left := due.Sub(now)
		switch p := r.Float64(); {
		case p < 0.15:
			say(between(0, left), "dispute_accepted")
			return records
		case p < 0.30:
			say(left, "dispute_expired")
			return records
		}
		wait, chance := between(0, left), 0.5
		if r.IntN(2) == 0 {
			wait = between(left-day, left)
		}
		if left-wait < day {
			chance = 0.35
		}
		version++
		then(wait, "disputes.evidence_sent", contracts.EvidenceSent{DisputeID: id, MerchantID: merchant, Round: round, Version: version})
		won := r.Float64() < chance
		decided(won, round)
		if !won || round == 2 || r.Float64() > 0.12 {
			return records
		}
		version++
		say(between(day, 14*day), "second_round_opened")
		due = now.Add(7 * day)
	}
}

// newID looks like the ids that package uuid makes, and can be made again.
func newID(r *rand.Rand) string {
	var b [16]byte
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Fast is a Disk that never waits for the disk. It's for building an archive that nobody
// needs to be safe.
type Fast struct{ archive.Disk }

type fastFile struct{ archive.File }

func (fastFile) Sync() error { return nil }

// SyncFolder implements archive.Disk.
func (Fast) SyncFolder(string) error { return nil }

// Create implements archive.Disk.
func (d Fast) Create(name string) (archive.File, error) {
	f, err := d.Disk.Create(name)
	return fastFile{f}, err
}

// Keep gives records to a Writer the way the broker would, in batches of this size.
func Keep(d archive.Disk, size int, records []archive.Record) error {
	var clock atomic.Int64
	w := archive.NewWriter(d, size, time.Minute, func() time.Time {
		return time.Unix(0, clock.Load()+rand.Int64N(int64(2*time.Second)))
	})
	for batch := range slices.Chunk(records, size) {
		clock.Store(batch[len(batch)-1].Time.UnixNano())
		if len(batch) < size { // the last one would wait for its pause
			w = archive.NewWriter(d, len(batch), time.Minute, func() time.Time { return time.Unix(0, clock.Load()) })
		}
		var wg sync.WaitGroup
		errs := make([]error, len(batch))
		for i, r := range batch {
			wg.Go(func() { errs[i] = w.Keep(context.Background(), r.Message()) })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return err
		}
	}
	return nil
}

// Times are how long several runs of one thing took, the fastest first.
type Times []time.Duration

// Take runs f that often, and once more before that to warm up.
func Take(runs int, f func() error) (Times, error) {
	var all Times
	for i := range runs + 1 {
		start := time.Now()
		if err := f(); err != nil {
			return nil, err
		}
		if i > 0 {
			all = append(all, time.Since(start))
		}
	}
	slices.Sort(all)
	return all, nil
}

// String is the median, and then the fastest and the slowest run.
func (t Times) String() string {
	return fmt.Sprintf("%9s   %9s to %s", Short(t[len(t)/2]), Short(t[0]), Short(t[len(t)-1]))
}

// Short prints a time with three digits that matter.
func Short(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return fmt.Sprintf("%.1f µs", float64(d)/1e3)
	case d < 100*time.Millisecond:
		return fmt.Sprintf("%.1f ms", float64(d)/1e6)
	case d < time.Second:
		return fmt.Sprintf("%.0f ms", float64(d)/1e6)
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

// Number prints 1234567 as 1,234,567.
func Number[T int | int64](n T) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Check ends the program when err isn't nil.
func Check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
