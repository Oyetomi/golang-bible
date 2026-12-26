package bounded

import "sync"

// Run calls every job and waits for all of them. At most limit run at once.
func Run(limit int, jobs []func()) {
	permits := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for _, job := range jobs {
		permits <- struct{}{}
		wg.Go(func() {
			defer func() { <-permits }()
			job()
		})
	}
	wg.Wait()
}
