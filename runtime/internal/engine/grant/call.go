package grant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The fields of a connector.called value, and its three outcomes.
const (
	keyStep         = "step"
	keyConnection   = "connection"
	keyTool         = "tool"
	keyAccess       = "access"
	keyOutcome      = "outcome"
	keyHash         = "hash"
	keySource       = "source"
	keyReason       = "reason"
	outcomeExecuted = "executed"
	outcomeRefused  = "refused"
	outcomeFailed   = "failed"
)

// Stated is a failure the guard itself saw: the call did not leave, or the server answered that it did not act.
// It is not the worker's word, so live mode takes it as stated and a write that got it is known to have sent nothing.
type Stated struct {
	Message   string
	Untrusted bool
	// Refused marks a call the guard stopped before anything left, which has its own event already.
	Refused bool
}

func (s *Stated) Error() string {
	return s.Message
}

// StatedUntrusted tells whether an error is a failure the guard saw whose words may not be trusted.
func StatedUntrusted(err error) bool {
	var seen *Stated
	return errors.As(err, &seen) && seen.Untrusted
}

// Caller makes the call of a tool on an mcp connection for the guard.
type Caller interface {
	Call(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// Call is one call of a connector tool, and how the audit trail is told of it with a connector.called value.
type Call struct {
	Step      *plan.Step
	Input     any
	Ref       *events.StepRef
	Tools     *connections.Tools
	Connector Caller
	Live      bool
	Tell      func(value map[string]any)
}

// Send makes the call of a connector tool in live mode. The worker holds no key and sees no server, so it is never
// asked. The tool and the input are checked again here, as a retry may have mapped a new input.
func (c Call) Send(ctx context.Context) (wire.ExecuteResponse, error) {
	tool, err := Tool(c.Tools, c.Step)
	if err == nil {
		err = InputRefusal(c.Step.Tool, tool, c.Input)
	}
	if err == nil {
		err = Uncallable(c.Connector, c.Tools, c.Step, c.Input)
	}
	if err != nil {
		c.Refused(err)
		return wire.ExecuteResponse{}, &Stated{Message: err.Error(), Refused: true}
	}
	output, err := c.Connector.Call(ctx, tool, c.Input)
	var failure *connector.Failure
	if errors.As(err, &failure) {
		return wire.ExecuteResponse{}, &Stated{Message: failure.Message, Untrusted: failure.Untrusted}
	}
	if err != nil {
		return wire.ExecuteResponse{}, fmt.Errorf("%w: %w", wire.ErrNoAnswer, err)
	}
	return wire.ExecuteResponse{Output: output}, nil
}

// Ended leaves the event of a connector tool that answered, or that was tried and gave no usable answer: the far side
// said it did not act, its answer was refused, or no answer came, so a write may have been sent. A failure carries no
// words of its own, which are on the events of the step itself. A call the guard refused has its event already.
func (c Call) Ended(answer wire.ExecuteResponse, err error) {
	var stated *Stated
	switch {
	case err == nil:
		value := c.value(outcomeExecuted)
		if source := Source(c.Live, answer.Source); source != "" {
			value[keySource] = source
		}
		c.Tell(value)
	case !errors.As(err, &stated) || !stated.Refused:
		value := c.value(outcomeFailed)
		if c.Live {
			value[keySource] = SourceLive
		}
		c.Tell(value)
	}
}

// Refused leaves the event of a connector tool the guard stopped before any call. A step on a tool the project wrote
// leaves none.
func (c Call) Refused(err error) {
	if !IsConnector(c.Step) {
		return
	}
	value := c.value(outcomeRefused)
	value[keyReason] = err.Error()
	c.Tell(value)
}

// value names a connector tool for the audit trail: its connection, its grant name, read or write, and the hash the
// build compiled when the tools table holds the tool. It never carries an input or an answer.
func (c Call) value(outcome string) map[string]any {
	connection, _, _ := strings.Cut(c.Step.Tool, "/")
	value := map[string]any{
		keyStep: c.Ref, keyConnection: connection, keyTool: c.Step.Tool, keyAccess: c.Step.Access, keyOutcome: outcome,
	}
	if tool, ok := c.Tools.Find(c.Step.Tool); ok && tool.Hash != "" {
		value[keyHash] = tool.Hash
	}
	return value
}
