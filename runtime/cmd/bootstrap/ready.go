package main

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"time"
)

// readyLimit is how long a warm-up ping waits for the guard: longer than the 16 to 33 seconds a paused run database
// takes to resume, and inside the 55 seconds the driver waits for an answer.
const readyLimit = 50 * time.Second

// errNotReady says the guard does not serve: it ended, or it was not ready in time.
var errNotReady = errors.New("bootstrap: the guard is not ready")

// ending gives a channel that closes once the process ended, at once when it never started.
func ending(process *exec.Cmd) <-chan struct{} {
	ended := make(chan struct{})
	if process == nil {
		close(ended)
		return ended
	}
	go func() {
		_, _ = process.Process.Wait()
		close(ended)
	}()
	return ended
}

// ready gives what waits until the guard answers a request. The guard takes connections from its first moment and
// answers none before its store is open and each of its schedules is armed, so an answer of any status says both.
func (img image) ready(guard string, ended <-chan struct{}) func(context.Context) error {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context) error {
		waiting, stop := context.WithTimeout(ctx, readyLimit)
		defer stop()
		go func() {
			select {
			case <-ended:
				stop()
			case <-waiting.Done():
			}
		}()
		for waiting.Err() == nil {
			if answers(waiting, client, guard) {
				return nil
			}
			img.rest(waiting)
		}
		return errNotReady
	}
}

func answers(ctx context.Context, client *http.Client, address string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address+"/", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}
