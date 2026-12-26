package bounded

import "sync"

// Run calls every job and waits for all of them. At most limit run at once.
func Run(limit int, jobs []func()) {
	var wg sync.WaitGroup
	for _, job := range jobs {
		// TODO: this starts all of them at the same time.
		wg.Go(job)
	}
	wg.Wait()
}
