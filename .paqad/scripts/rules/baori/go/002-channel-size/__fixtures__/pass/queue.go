package queue

// A comment that says make(chan int, 10) is not code.
func newQueue() chan func() error {
	return make(chan func() error)
}
