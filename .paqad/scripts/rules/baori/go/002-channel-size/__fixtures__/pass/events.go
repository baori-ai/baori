package events

// eventBuffer holds one batch of events; see the module doc for why.
const eventBuffer = 64

func channels() (chan struct{}, chan int, chan string) {
	done := make(chan struct{})
	one := make(chan int, 1)
	batch := make(chan string, eventBuffer)
	return done, one, batch
}
