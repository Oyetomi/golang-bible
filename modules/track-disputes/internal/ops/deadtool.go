package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"
)

// DeadLetter is a plain operational view of one message sitting in the DEAD stream.
type DeadLetter struct {
	Number   uint64
	Listener string
	Subject  string
	About    string
	Class    string
	Reason   string
	Tries    int
	Returns  int
	PutAside time.Time
}

// DeadStore is the minimal interface the dead-letter operator tool needs from the broker.
type DeadStore interface {
	ListDead(ctx context.Context) ([]DeadLetter, error)
	SendBack(ctx context.Context, number uint64) error
}

// DeadSummary summarizes what is sitting in DEAD after optional filtering.
type DeadSummary struct {
	Total      int
	ByListener map[string]int
	Shown      []DeadLetter
	OldestAge  time.Duration
}

// InspectDead reads the DEAD stream, counts letters per listener, and returns up to
// limit matching letters (oldest first). An empty listener matches all listeners.
func InspectDead(ctx context.Context, store DeadStore, listener string, limit int, now time.Time) (DeadSummary, error) {
	all, err := store.ListDead(ctx)
	if err != nil {
		return DeadSummary{}, err
	}
	sum := DeadSummary{ByListener: map[string]int{}}
	for _, l := range all {
		sum.ByListener[l.Listener]++
		if listener != "" && l.Listener != listener {
			continue
		}
		sum.Total++
		if !l.PutAside.IsZero() && now.After(l.PutAside) {
			if age := now.Sub(l.PutAside); age > sum.OldestAge {
				sum.OldestAge = age
			}
		}
		if limit <= 0 || len(sum.Shown) < limit {
			sum.Shown = append(sum.Shown, l)
		}
	}
	return sum, nil
}

// WriteDeadSummary prints a readable night-shift table of DEAD letters.
func WriteDeadSummary(out io.Writer, sum DeadSummary, now time.Time) {
	if sum.Total == 0 {
		fmt.Fprintln(out, "DEAD is empty.")
		return
	}
	listeners := make([]string, 0, len(sum.ByListener))
	for k := range sum.ByListener {
		listeners = append(listeners, k)
	}
	sort.Strings(listeners)
	fmt.Fprintf(out, "DEAD letters: %d (oldest %s)\n", sum.Total, sum.OldestAge.Truncate(time.Second))
	for _, name := range listeners {
		fmt.Fprintf(out, "  %-16s %d\n", name, sum.ByListener[name])
	}
	for _, l := range sum.Shown {
		age := time.Duration(0)
		if !l.PutAside.IsZero() && now.After(l.PutAside) {
			age = now.Sub(l.PutAside).Truncate(time.Second)
		}
		fmt.Fprintf(out, "#%-4d %-12s %-34s about=%-6s class=%-9s tries=%d returns=%d age=%s  %s\n",
			l.Number, l.Listener, l.Subject, l.About, l.Class, l.Tries, l.Returns, age, l.Reason)
	}
}

// ReplayOptions selects which letters in DEAD to send back. Either Number > 0 (one
// canary letter) or Listener != "" with an explicit positive Limit must be set.
type ReplayOptions struct {
	Number   uint64 // send back one specific letter by sequence number
	Listener string // send back up to Limit letters for this listener
	Limit    int    // required safety cap when replaying by Listener
	DryRun   bool   // list matching letters without sending them back
}

// ReplayDead sends selected letters back to their original listener. Bulk replay without
// a listener and an explicit positive limit is refused so an operator cannot accidentally
// flood a recovering service with thousands of dead letters at once.
func ReplayDead(ctx context.Context, store DeadStore, opts ReplayOptions) ([]uint64, error) {
	if opts.Number > 0 {
		if opts.DryRun {
			return []uint64{opts.Number}, nil
		}
		if err := store.SendBack(ctx, opts.Number); err != nil {
			return nil, err
		}
		return []uint64{opts.Number}, nil
	}
	if opts.Listener == "" {
		return nil, errors.New("refusing to replay all listeners at once: name a --number or a --listener with --limit")
	}
	if opts.Limit <= 0 {
		return nil, errors.New("refusing uncapped bulk replay: set a positive --limit (start with 1 canary letter)")
	}
	all, err := store.ListDead(ctx)
	if err != nil {
		return nil, err
	}
	var chosen []uint64
	for _, l := range all {
		if l.Listener != opts.Listener {
			continue
		}
		chosen = append(chosen, l.Number)
		if len(chosen) >= opts.Limit {
			break
		}
	}
	if opts.DryRun {
		return chosen, nil
	}
	sent := make([]uint64, 0, len(chosen))
	for _, num := range chosen {
		if err := store.SendBack(ctx, num); err != nil {
			return sent, err
		}
		sent = append(sent, num)
	}
	return sent, nil
}
