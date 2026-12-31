package builder

import (
	"context"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// job is one build keyed by its source digest; a duplicate request waits on done and reads the same result.
type job struct {
	done   chan struct{}
	result chain.BuildResult
	err    error
}

// gate holds the build slots and the queue: Slots builds run at once, Queue wait, and a request past that is refused
// with builder-busy. A request for a source already running or waiting joins that build. in counts every build let in,
// from the moment it is let in until it gives its place back, so a build on its way from the queue to its slot counts
// once.
type gate struct {
	mu    sync.Mutex
	slots chan struct{}
	queue int
	in    int
	jobs  map[string]*job
}

func newGate(slots, queue int) *gate {
	return &gate{slots: make(chan struct{}, slots), queue: queue, jobs: map[string]*job{}}
}

// enter lets one more build in, or refuses it with builder-busy when the slots and the queue are full. The caller
// holds the lock. The place goes back once: by take when the wait ends early, by release otherwise.
func (g *gate) enter() error {
	if g.in >= cap(g.slots)+g.queue {
		return failed(CodeBusy)
	}
	g.in++
	return nil
}

// join gives the build of source and whether the caller owns it. A new build that finds every slot and the whole
// queue in use is refused with builder-busy.
func (g *gate) join(source string) (*job, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if running, ok := g.jobs[source]; ok {
		return running, false, nil
	}
	if err := g.enter(); err != nil {
		return nil, false, err
	}
	made := &job{done: make(chan struct{})}
	g.jobs[source] = made
	return made, true, nil
}

// take waits for a slot for a build that was let in and gives how long it waited. It ends early with ctx, and then
// gives the build's place back.
func (g *gate) take(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	select {
	case g.slots <- struct{}{}:
		return time.Since(start), nil
	case <-ctx.Done():
		g.mu.Lock()
		defer g.mu.Unlock()
		g.in--
		return time.Since(start), ctx.Err()
	}
}

// queued waits for a slot as a queued request: refused with builder-busy when every slot and the whole queue are in
// use, and otherwise let in until a slot is free. It ends early with ctx.
func (g *gate) queued(ctx context.Context) error {
	g.mu.Lock()
	err := g.enter()
	g.mu.Unlock()
	if err != nil {
		return err
	}
	_, err = g.take(ctx)
	return err
}

// release frees a slot taken by take and gives the build's place back, as one step for whoever asks next.
func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	<-g.slots
	g.in--
}

// finish records the build's result for everyone who joined it and forgets the source.
func (g *gate) finish(source string, done *job) {
	g.mu.Lock()
	delete(g.jobs, source)
	g.mu.Unlock()
	close(done.done)
}

// wait waits for a build another request owns.
func (j *job) wait(ctx context.Context) (chain.BuildResult, error) {
	select {
	case <-j.done:
		return j.result, j.err
	case <-ctx.Done():
		return chain.BuildResult{}, ctx.Err()
	}
}
