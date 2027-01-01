package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/ops"
)

type natsDeadStore struct{ broker *messaging.Broker }

func (s natsDeadStore) ListDead(ctx context.Context) ([]ops.DeadLetter, error) {
	var out []ops.DeadLetter
	for l, err := range s.broker.Letters(ctx) {
		if err != nil {
			return nil, err
		}
		out = append(out, ops.DeadLetter{
			Number:   l.Number,
			Listener: l.Listener,
			Subject:  l.Subject,
			About:    l.About,
			Class:    string(l.Class),
			Reason:   l.Reason,
			Tries:    l.Tries,
			Returns:  l.Returns,
			PutAside: l.PutAside,
		})
	}
	return out, nil
}

func (s natsDeadStore) SendBack(ctx context.Context, number uint64) error {
	return s.broker.SendBack(ctx, number)
}

// runLetters inspects the DEAD stream using NATS_URL.
//
//	disputesctl letters [listener] [limit]
func runLetters(ctx context.Context, natsURL string, args []string, out io.Writer) error {
	if natsURL == "" {
		return errors.New("NATS_URL isn't set: letters reads the broker's DEAD stream directly")
	}
	var listener string
	limit := 20
	if len(args) >= 1 {
		listener = args[0]
	}
	if len(args) == 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n <= 0 {
			return fmt.Errorf("limit has to be a positive whole number, not %q", args[1])
		}
		limit = n
	}
	broker, err := messaging.Connect(ctx, natsURL, messaging.Options{})
	if err != nil {
		return err
	}
	defer broker.Close()
	now := time.Now().UTC()
	sum, err := ops.InspectDead(ctx, natsDeadStore{broker}, listener, limit, now)
	if err != nil {
		return err
	}
	ops.WriteDeadSummary(out, sum, now)
	return nil
}

// runSendBack replays one letter by sequence number, or up to limit letters for one listener.
//
//	disputesctl send-back <number>
//	disputesctl send-back <listener> <limit> [--dry-run]
func runSendBack(ctx context.Context, natsURL string, args []string, out io.Writer) error {
	if natsURL == "" {
		return errors.New("NATS_URL isn't set: send-back writes to the broker directly")
	}
	var opts ops.ReplayOptions
	switch len(args) {
	case 1:
		num, err := strconv.ParseUint(args[0], 10, 64)
		if err != nil || num == 0 {
			return fmt.Errorf("letter number has to be a positive integer, not %q", args[0])
		}
		opts.Number = num
	case 2, 3:
		opts.Listener = args[0]
		limit, err := strconv.Atoi(args[1])
		if err != nil || limit <= 0 {
			return fmt.Errorf("limit has to be a positive whole number, not %q", args[1])
		}
		opts.Limit = limit
		if len(args) == 3 {
			if args[2] != "--dry-run" {
				return fmt.Errorf("unknown flag %q; only --dry-run is supported", args[2])
			}
			opts.DryRun = true
		}
	default:
		return errUsage
	}
	broker, err := messaging.Connect(ctx, natsURL, messaging.Options{})
	if err != nil {
		return err
	}
	defer broker.Close()
	sent, err := ops.ReplayDead(ctx, natsDeadStore{broker}, opts)
	if err != nil {
		return err
	}
	if opts.DryRun {
		fmt.Fprintf(out, "dry-run: would send back %d letter(s): %v\n", len(sent), sent)
		return nil
	}
	fmt.Fprintf(out, "sent back %d letter(s): %v\n", len(sent), sent)
	return nil
}

func natsURLFromEnv() string { return os.Getenv("NATS_URL") }
