package slowtool

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// keyWaited keeps a parked wait's length as the step shows it once done.
const keyWaited = "waited"

// ParkWait is a wait longer than the park threshold, parked rather than slept (split rule 1): it waits as a step on a
// ticket no one holds, whose deadline is the wait's end, so the deadline wake resumes the run in any guard process and
// no process runs in between.
func ParkWait(runID, path string, end time.Time, text string) store.StepResult {
	marker := Marker(runID, path, end.Truncate(time.Second).Add(time.Second))
	marker[keyWaited] = text
	return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: Event(path, 1), Output: marker}
}

// waited ends a parked wait whose end came: done, showing how long it waited.
func waited(res store.StepResult) store.StepResult {
	marker, _ := res.Output.(map[string]any)
	done := res
	done.Status, done.Awaiting, done.Attempt = events.StatusDone, "", 1
	done.Output = map[string]any{keyWaited: marker[keyWaited]}
	return done
}
