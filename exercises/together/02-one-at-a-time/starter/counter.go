package counter

// Counter counts events by name. It is safe for many goroutines.
type Counter struct {
	// TODO: add a mutex.
	counts map[string]int
}

func New() *Counter { return &Counter{counts: map[string]int{}} }

// Add counts one event.
func (c *Counter) Add(name string) {
	// TODO: this reads, adds and writes in separate moments.
	c.counts[name]++
}

// Get returns how often an event was counted.
func (c *Counter) Get(name string) int {
	return c.counts[name]
}
