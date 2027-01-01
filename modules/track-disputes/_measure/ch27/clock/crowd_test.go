package main

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// 1,000 programs ask a service that is away for a minute. All of them lost their answer
// at the same moment. We count what arrives when it's back.
func TestMeasureCrowd(t *testing.T) {
	const programs, away = 1_000, time.Minute
	fmt.Printf("%d programs lose their answer at the same moment, and the service is away for %v\n\n", programs, away)
	fmt.Printf("%-44s %26s %26s\n", "pause between two tries", "most in one 100 ms after", "all answered after")
	for _, way := range []struct {
		name  string
		pause func() time.Duration
	}{
		{"always 5 s", func() time.Duration { return 5 * time.Second }},
		{"5 s, and up to half a second more", func() time.Duration { return 5*time.Second + rand.N(500*time.Millisecond) }},
		{"anything up to 5 s", func() time.Duration { return rand.N(5*time.Second) + time.Millisecond }},
	} {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			var mu sync.Mutex
			slots := map[int]int{}
			var last time.Duration
			var wg sync.WaitGroup
			for range programs {
				wg.Go(func() {
					for {
						time.Sleep(way.pause())
						since := time.Since(start) - away
						if since < 0 {
							continue
						}
						mu.Lock()
						slots[int(since/(100*time.Millisecond))]++
						last = max(last, since)
						mu.Unlock()
						return
					}
				})
			}
			wg.Wait()
			most := 0
			for _, n := range slots {
				most = max(most, n)
			}
			fmt.Printf("%-44s %26d %26s\n", way.name, most, last.Round(100*time.Millisecond))
		})
	}
}
