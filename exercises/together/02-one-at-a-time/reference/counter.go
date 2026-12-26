package counter

import "sync"

// Counter counts events by name. It is safe for many goroutines.
type Counter struct {
	mu     sync.Mutex
	counts map[string]int
}

func New() *Counter { return &Counter{counts: map[string]int{}} }

// Add counts one event.
func (c *Counter) Add(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts[name]++
}

// Get returns how often an event was counted.
func (c *Counter) Get(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[name]
}
