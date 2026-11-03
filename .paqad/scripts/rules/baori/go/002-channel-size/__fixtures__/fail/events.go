package events

func channels() chan string {
	batch := make(chan string, 64)
	return batch
}
