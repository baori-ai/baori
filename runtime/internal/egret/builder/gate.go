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
// with builder-busy. A request for a source already running or waiting joins that build.
type gate struct {
	mu      sync.Mutex
	slots   chan struct{}
	queue   int
	waiting int
	jobs    map[string]*job
}

func newGate(slots, queue int) *gate {
	return &gate{slots: make(chan struct{}, slots), queue: queue, jobs: map[string]*job{}}
}

// join gives the build of source and whether the caller owns it. A new build that finds no free slot and a full
// queue is refused with builder-busy.
func (g *gate) join(source string) (*job, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if running, ok := g.jobs[source]; ok {
		return running, false, nil
	}
	if len(g.slots) == cap(g.slots) && g.waiting >= g.queue {
		return nil, false, failed(CodeBusy)
	}
	made := &job{done: make(chan struct{})}
	g.jobs[source] = made
	g.waiting++
	return made, true, nil
}

// take waits for a slot and gives how long the build waited. It ends early with ctx.
func (g *gate) take(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	select {
	case g.slots <- struct{}{}:
		return time.Since(start), nil
	case <-ctx.Done():
		return time.Since(start), ctx.Err()
	}
}

// leave takes a build that waited off the queue.
func (g *gate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.waiting--
}

// release frees a slot taken by take.
func (g *gate) release() {
	<-g.slots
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
