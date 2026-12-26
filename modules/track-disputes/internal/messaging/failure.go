package messaging

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

// A Class says whether it makes sense to try a failed message again.
type Class string

const (
	ClassTemporary Class = "temporary" // the same work can succeed later
	ClassPermanent Class = "permanent" // it will fail every time
	ClassMalformed Class = "malformed" // nobody can read the message
)

type classified struct {
	class Class
	error
}

func (c *classified) Unwrap() error { return c.error }

// Permanent marks err: trying again can't help. A handler says so when it knows.
func Permanent(err error) error { return mark(ClassPermanent, err) }

// Malformed marks err: the message can't be read. Whoever reads it says so.
func Malformed(err error) error { return mark(ClassMalformed, err) }

func mark(class Class, err error) error {
	if err == nil {
		return nil
	}
	return &classified{class, err}
}

// ClassOf returns the class of a failure. One that nobody has marked is temporary: a
// few tries for nothing are cheap, and giving up on work that would have succeeded
// isn't.
func ClassOf(err error) Class {
	if c, ok := errors.AsType[*classified](err); ok {
		return c.class
	}
	return ClassTemporary
}

// Pause is how long to wait after so many failures: first, then twice as long each
// time, up to longest. Half of it is random, so that messages which failed together
// don't all come back together.
func Pause(first, longest time.Duration, failures int) time.Duration {
	pause := first
	for range failures - 1 {
		if pause *= 2; pause >= longest {
			break
		}
	}
	pause = min(pause, longest)
	return pause/2 + rand.N(pause/2+1)
}

// Retry tries again after a temporary failure, at most so many times in all. The
// message stays in hand and the ones behind it wait, so this is only for trouble that
// is over in a moment.
func Retry(tries int, first time.Duration) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, m Message) error {
			for try := 1; ; try++ {
				err := next(ctx, m)
				if err == nil || ClassOf(err) != ClassTemporary || try == tries {
					return err
				}
				select {
				case <-time.After(Pause(first, time.Second, try)):
				case <-ctx.Done():
					return err // it says more than "context deadline exceeded"
				}
			}
		}
	}
}
