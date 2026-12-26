package stream

// Stream sends every payment on the returned channel, in order.
func Stream(payments []int) <-chan int {
	out := make(chan int)
	go func() {
		for _, p := range payments {
			out <- p
		}
		// TODO: tell the receiver that nothing more is coming.
	}()
	return out
}
