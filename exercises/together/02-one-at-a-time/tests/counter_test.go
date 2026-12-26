package counter

import (
	"reflect"
	"sync"
	"testing"
)

func TestCounter(t *testing.T) {
	t.Run("one goroutine can count", func(t *testing.T) {
		c := New()
		c.Add("paid")
		c.Add("paid")
		if got := c.Get("paid"); got != 2 {
			t.Errorf("after two adds the count is %d", got)
		}
	})
	t.Run("a hundred goroutines lose nothing", func(t *testing.T) {
		// Without a lock Go can stop the whole program with "concurrent map
		// writes", which would hide the other rules. Check for one first.
		if !hasLock(reflect.TypeFor[Counter]()) {
			t.Fatal("Counter has no sync.Mutex or sync.RWMutex yet")
		}
		c := New()
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				c.Add("paid")
				c.Get("paid")
			})
		}
		wg.Wait()
		if got := c.Get("paid"); got != 100 {
			t.Errorf("after 100 adds the count is %d", got)
		}
	})
}

func hasLock(typ reflect.Type) bool {
	for i := range typ.NumField() {
		field := typ.Field(i).Type
		if field == reflect.TypeFor[sync.Mutex]() || field == reflect.TypeFor[sync.RWMutex]() {
			return true
		}
	}
	return false
}
