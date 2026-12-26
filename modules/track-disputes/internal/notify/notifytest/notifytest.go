// Package notifytest has a Sender for tests.
package notifytest

import (
	"context"
	"slices"
	"sync"

	"meridian/internal/notify"
)

// A Mailbox keeps every letter, and sends none. It's safe for many goroutines.
type Mailbox struct {
	mu      sync.Mutex
	letters []notify.Letter
	broken  error
}

// Send implements notify.Sender.
func (m *Mailbox) Send(_ context.Context, l notify.Letter) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broken != nil {
		return m.broken
	}
	m.letters = append(m.letters, l)
	return nil
}

// Break makes every Send fail with err, until somebody calls it with nil.
func (m *Mailbox) Break(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.broken = err
}

// Letters returns what was sent so far.
func (m *Mailbox) Letters() []notify.Letter {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.letters)
}
