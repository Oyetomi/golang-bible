package stream

// Stream sends every payment on the returned channel, in order.
func Stream(payments []int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for _, p := range payments {
			out <- p
		}
	}()
	return out
}
