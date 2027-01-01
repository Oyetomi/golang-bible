// Archiveq writes the same 100,000 disputes' published events into chapter 21's
// archive, measures its disk size, and runs chapter 24's three questions against it
// using internal/archive/questions.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"meridian/internal/archive"
	"meridian/internal/archive/questions"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/sourced"
	"meridian/measure/made"
)

func main() {
	n := flag.Int("disputes", 100_000, "how many disputes")
	runs := flag.Int("runs", 5, "how many runs of each question")
	ahead := flag.Int("ahead", 8, "days read in parallel")
	flag.Parse()
	if err := measure(context.Background(), *n, *runs, *ahead); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, n, runs, ahead int) error {
	var (
		allRecords     []archive.Record
		disputeRecords []archive.Record
		disputeEvents  int
		moneyEvents    int
		entry          int64
	)

	add := func(id string, at time.Time, ev messaging.Event, isDispute bool) error {
		data, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		entry++
		rec := archive.Record{
			ID:            fmt.Sprintf("ev-%d", entry),
			Subject:       "event." + ev.EventName(),
			About:         id,
			Time:          at.UTC(),
			KeptAt:        at.UTC(),
			CorrelationID: id,
			Data:          data,
		}
		allRecords = append(allRecords, rec)
		if isDispute {
			disputeEvents++
			disputeRecords = append(disputeRecords, rec)
		} else {
			moneyEvents++
		}
		return nil
	}

	const day = 24 * time.Hour
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("D-%d", i)
		story := made.Story(i)
		var d sourced.Dispute
		var held, early int64
		for _, m := range story {
			d = sourced.Apply(d, m.Event)
			merchant := string(d.Merchant)
			amount := d.Amount.Minor()
			currency := d.Amount.Currency()
			ver := int64(d.Version)

			switch e := m.Event.(type) {
			case sourced.DisputeOpened:
				if err := add(id, m.At, contracts.DisputeOpened{
					DisputeID: id, MerchantID: merchant, PaymentID: string(e.Payment),
					AmountCents: amount, Currency: currency, Reason: e.Reason,
					EvidenceDueAt: e.EvidenceDueAt, AnswerBy: e.EvidenceDueAt.Add(3 * day), Version: ver,
				}, true); err != nil {
					return err
				}
				held = amount
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}

			case sourced.EarlyCreditGiven:
				// disputes does not publish early_credit_given; ledger publishes money_moved.
				early += e.Amount.Minor()
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}

			case sourced.EvidenceSent:
				if err := add(id, m.At, contracts.EvidenceSent{
					DisputeID: id, MerchantID: merchant, Round: d.Round, Version: ver,
				}, true); err != nil {
					return err
				}

			case sourced.DisputeAccepted:
				if err := add(id, m.At, contracts.DisputeAccepted{
					DisputeID: id, MerchantID: merchant, AmountCents: amount, Currency: currency, Round: d.Round, Version: ver,
				}, true); err != nil {
					return err
				}
				held, early = 0, 0
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}

			case sourced.DisputeExpired:
				if err := add(id, m.At, contracts.DisputeExpired{
					DisputeID: id, MerchantID: merchant, AmountCents: amount, Currency: currency, Round: d.Round, Version: ver,
				}, true); err != nil {
					return err
				}
				held, early = 0, 0
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}

			case sourced.DisputeWon:
				if err := add(id, m.At, contracts.DisputeDecided{
					DisputeID: id, MerchantID: merchant, AmountCents: amount, Currency: currency, Round: d.Round, Won: true, Version: ver,
				}, true); err != nil {
					return err
				}
				held, early = 0, 0
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}

			case sourced.DisputeLost:
				if err := add(id, m.At, contracts.DisputeDecided{
					DisputeID: id, MerchantID: merchant, AmountCents: amount, Currency: currency, Round: d.Round, Won: false, Version: ver,
				}, true); err != nil {
					return err
				}
				held, early = 0, 0
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}

			case sourced.SecondRoundOpened:
				if err := add(id, m.At, contracts.SecondRoundOpened{
					DisputeID: id, MerchantID: merchant, AmountCents: amount, Currency: currency, Reason: d.Reason,
					EvidenceDueAt: e.EvidenceDueAt, AnswerBy: e.EvidenceDueAt.Add(3 * day), Version: ver,
				}, true); err != nil {
					return err
				}
				held = amount
				if err := add(id, m.At, contracts.MoneyMoved{
					DisputeID: id, HeldCents: held, EarlyCents: early, Currency: currency, Entry: entry + 1,
				}, false); err != nil {
					return err
				}
			}
		}
	}

	tmp, err := os.MkdirTemp("", "ch24-archive-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	// Measure disputes.* only archive size first, then the full published archive (disputes.* + ledger.money_moved).
	disputesDir := filepath.Join(tmp, "disputes-only")
	df, err := archive.OpenFolder(disputesDir)
	if err != nil {
		return err
	}
	if err := archive.Import(df, "", made.Today, disputeRecords); err != nil {
		df.Close()
		return err
	}
	df.Close()
	disputesBytes, disputesFiles, err := folderBytes(disputesDir)
	if err != nil {
		return err
	}

	fullDir := filepath.Join(tmp, "full")
	ff, err := archive.OpenFolder(fullDir)
	if err != nil {
		return err
	}
	defer ff.Close()
	if err := archive.Import(ff, "", made.Today, allRecords); err != nil {
		return err
	}
	fullBytes, fullFiles, err := folderBytes(fullDir)
	if err != nil {
		return err
	}

	fmt.Printf("%d disputes, %d archived events (%d disputes.* + %d ledger.money_moved), %d daily .jsonl.gz files\n\n",
		n, len(allRecords), disputeEvents, moneyEvents, fullFiles)
	fmt.Printf("archive size on disk (1 merged .jsonl.gz file per day):\n")
	fmt.Printf("  disputes.* only (%d events, %d days):    %5.1f MB   %d bytes/dispute   %d bytes/event\n",
		disputeEvents, disputesFiles, float64(disputesBytes)/1e6, disputesBytes/int64(n), disputesBytes/int64(disputeEvents))
	fmt.Printf("  with ledger.money_moved (%d events):    %5.1f MB   %d bytes/dispute   %d bytes/event\n\n",
		len(allRecords), float64(fullBytes)/1e6, fullBytes/int64(n), fullBytes/int64(len(allRecords)))

	a := archive.New(ff.Files(), ahead)
	yearFrom := made.D17.AddDate(0, 0, -2)
	yearTo := made.Today.Add(time.Second)

	// Question 1a: D-17 history using opened_at..closed_at from the row (59 days).
	d17From := time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC)
	d17To := time.Date(2027, time.April, 29, 0, 0, 0, 0, time.UTC)
	var d17Hist []archive.Record
	tookQ1Span, err := made.Take(runs, func() error {
		var err error
		d17Hist, err = questions.History(ctx, a, "D-17", d17From, d17To)
		return err
	})
	if err != nil {
		return err
	}
	tookQ1Year, err := made.Take(runs, func() error {
		h, err := questions.History(ctx, a, "D-17", yearFrom, yearTo)
		if err == nil && len(h) != len(d17Hist) {
			return fmt.Errorf("year history had %d events, span had %d", len(h), len(d17Hist))
		}
		return err
	})
	if err != nil {
		return err
	}
	fmt.Printf("== 1. How did D-17 come to be lost? (archive, %d parallel days, %d runs)\n", ahead, runs)
	for _, r := range d17Hist {
		detail := ""
		if strings.HasSuffix(r.Subject, "dispute_decided") {
			var d struct{ Won bool `json:"won"` }
			_ = json.Unmarshal(r.Data, &d)
			if d.Won {
				detail = " (won=true)"
			} else {
				detail = " (won=false)"
			}
		} else if strings.HasSuffix(r.Subject, "money_moved") {
			var m struct {
				Held  int64 `json:"held_cents"`
				Early int64 `json:"early_cents"`
			}
			_ = json.Unmarshal(r.Data, &m)
			detail = fmt.Sprintf(" (held=%d, early=%d)", m.Held, m.Early)
		}
		fmt.Printf("  %s  %-34s%s\n", r.Time.UTC().Format("2 Jan 2006 15:04"), r.Subject, detail)
	}
	fmt.Printf("  row span (1 Mar to 28 Apr, 59 days): %v\n", tookQ1Span)
	fmt.Printf("  full year (366 days):                %v\n\n", tookQ1Year)

	// Question 2: How many disputes were waiting when June 2027 ended?
	july1 := time.Date(2027, time.July, 1, 0, 0, 0, 0, time.UTC)
	var waiting int
	tookQ2, err := made.Take(runs, func() error {
		var err error
		waiting, err = questions.WaitingAt(ctx, a, july1)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Printf("== 2. How many disputes were waiting when June 2027 ended? (archive, %d runs)\n", runs)
	fmt.Printf("  waiting: %d\n", waiting)
	fmt.Printf("  time:    %v\n\n", tookQ2)

	// Question 3: Do merchants who answer on the last day lose more often?
	var earlier, lastDay questions.Outcomes
	tookQ3, err := made.Take(runs, func() error {
		var err error
		earlier, lastDay, err = questions.LastDay(ctx, a, yearFrom, yearTo)
		return err
	})
	if err != nil {
		return err
	}
	pct := func(o questions.Outcomes) float64 {
		return 100.0 * float64(o.Lost) / float64(o.Won+o.Lost)
	}
	fmt.Printf("== 3. Do merchants who answer on the last day lose more often? (archive, %d runs)\n", runs)
	fmt.Printf("  earlier:         %d disputes, %.1f%% lost (%d won, %d lost)\n", earlier.Won+earlier.Lost, pct(earlier), earlier.Won, earlier.Lost)
	fmt.Printf("  on the last day: %d disputes, %.1f%% lost (%d won, %d lost)\n", lastDay.Won+lastDay.Lost, pct(lastDay), lastDay.Won, lastDay.Lost)
	fmt.Printf("  time:            %v\n", tookQ3)
	return nil
}

func folderBytes(root string) (total int64, files int, err error) {
	err = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		files++
		return nil
	})
	return total, files, err
}
