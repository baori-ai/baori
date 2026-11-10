package events

import (
	"strings"
	"sync"
)

// Live holds the model.text events of runs in memory only, for the event streams to send as they arrive. The event
// log never holds them: a replay plays from the final model.attempt and the step's output.
type Live struct {
	mu   sync.Mutex
	runs map[string]*liveRun
}

type placed struct {
	at    int
	event Event
}

// liveRun is one run's streamed text still held, each frame at its place, and the place of the next.
type liveRun struct {
	next   int
	frames []placed
}

// NewLive returns an empty store of streamed text.
func NewLive() *Live {
	return &Live{runs: map[string]*liveRun{}}
}

// Add keeps one model.text of a run.
func (l *Live) Add(runID string, event Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	run := l.runs[runID]
	if run == nil {
		run = &liveRun{}
		l.runs[runID] = run
	}
	run.frames = append(run.frames, placed{at: run.next, event: event})
	run.next++
}

// pathOf is the path of the step a model.text belongs to. The engine hands its step as a *StepRef; a value read
// back from JSON holds it as a map.
func pathOf(event Event) string {
	switch step := event.Value["step"].(type) {
	case *StepRef:
		if step != nil {
			return step.Path
		}
	case StepRef:
		return step.Path
	case map[string]any:
		path, _ := step["path"].(string)
		return path
	}
	return ""
}

// Clear forgets the streamed text of one step once its model call has ended.
func (l *Live) Clear(runID, path string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	run := l.runs[runID]
	if run == nil {
		return
	}
	kept := run.frames[:0]
	for _, frame := range run.frames {
		if pathOf(frame.event) != path {
			kept = append(kept, frame)
		}
	}
	run.frames = kept
}

// Since gives the frames of a run from a reader's place on, and the place after them.
func (l *Live) Since(runID string, place int) ([]Event, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	run := l.runs[runID]
	if run == nil {
		return nil, place
	}
	var found []Event
	for _, frame := range run.frames {
		if frame.at >= place {
			found = append(found, frame.event)
		}
	}
	return found, run.next
}

// CatchUp gives a reader that joins mid-stream, for each step still streaming, one model.text with the text so far
// of its latest attempt under the sequence number of its latest piece, and the place after every frame held.
func (l *Live) CatchUp(runID string) ([]Event, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	run := l.runs[runID]
	if run == nil {
		return nil, 0
	}
	latest := map[string]Event{}
	var order []string
	for _, frame := range run.frames {
		path := pathOf(frame.event)
		if _, seen := latest[path]; !seen {
			order = append(order, path)
		}
		latest[path] = frame.event
	}
	caught := make([]Event, 0, len(order))
	for _, path := range order {
		caught = append(caught, joined(run.frames, latest[path]))
	}
	return caught, run.next
}

// joined is the last piece of an attempt with the text of every piece of that attempt before it.
func joined(frames []placed, last Event) Event {
	var text strings.Builder
	for _, frame := range frames {
		if frame.event.Value[KeyAttemptID] == last.Value[KeyAttemptID] && pathOf(frame.event) == pathOf(last) {
			piece, _ := frame.event.Value[KeyText].(string)
			text.WriteString(piece)
		}
	}
	value := make(map[string]any, len(last.Value))
	for key, held := range last.Value {
		value[key] = held
	}
	value[KeyText] = text.String()
	caught := last
	caught.Value = value
	return caught
}
