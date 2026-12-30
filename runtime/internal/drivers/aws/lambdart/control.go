package lambdart

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
)

// ControlFunc hands a control event to the guard and gives the guard's answer. The bootstrap runs the guard's own
// command on the image's store; lambdart applies no control itself.
type ControlFunc func(ctx context.Context, event []byte) (json.RawMessage, error)

// control says whether the event is marked as the driver's control event. It is asked last of all, so the same bytes
// inside a request, a WebSocket message or a queue record are that request's content and never a control: only a direct
// invoke of the function carries them at the top, and AWS allows that to the gate's role and the function's own.
func (next invoked) control() bool {
	var mark string
	return json.Unmarshal(next.keys["baori"], &mark) == nil && mark == gateevent.Mark
}

// runControl refuses an event that does not read, before the guard is reached, then hands it over and answers what the
// guard says.
func (l Loop) runControl(ctx context.Context, next invoked) error {
	if _, err := gateevent.Read(next.raw); err != nil || l.Control == nil {
		return l.fail(ctx, next.id, errControlRefused)
	}
	bounded, cancel := l.bounded(ctx, next)
	defer cancel()
	answer, err := l.Control(bounded, next.raw)
	if err == nil && !json.Valid(answer) {
		err = errors.New("the guard gave no answer")
	}
	if err != nil {
		l.logf("lambdart: the control of invocation %s was not applied", next.id)
		return l.fail(ctx, next.id, errControlFailed)
	}
	return l.post(ctx, next.id, "/response", jsonType, answer, nil)
}
