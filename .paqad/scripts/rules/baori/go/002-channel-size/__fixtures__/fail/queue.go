package queue

func newQueue() (chan struct{ id int }, <-chan error) {
	jobs := make(chan struct{ id int }, 0x10)
	errs := make(chan error,
		2)
	return jobs, errs
}
