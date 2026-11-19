// Package modelcall makes the attempts of one AI step across its models: it asks again, waits, falls back to the next
// model, prices every attempt and refuses a call the plan does not grant or the run's budget no longer covers.
package modelcall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Models is what a guard with live models calls: the models file, one caller per model connection, and the time
// limit of one call. Left nil, every AI step is answered by its fake.
type Models struct {
	Table   *models.Table
	Callers map[string]models.Caller
	Limit   time.Duration
}

// Step is one AI step as its attempts see it, with the plan around it: the agent and its granted connections.
type Step struct {
	Path        string
	Name        string
	Model       string
	Input       any
	Schema      json.RawMessage
	Limit       time.Duration
	Agent       string
	Connections []string
	// Stream sends the answer's text live as it arrives; it is false for a step whose data is not public.
	Stream bool
	// Mode is the waiting mode the step asks for, empty to let the guard pick; Waiting says a caller waits for the run.
	Mode    string
	Waiting bool
}

// Host is what the run gives the attempts: its events, its budget ledger, its schema check and its clock.
type Host interface {
	// Emit appends a custom event about the step.
	Emit(name string, value map[string]any)
	// Reserve holds a call's worst case against every envelope of the step, or says why it does not fit.
	Reserve(id string, worst *events.Cost) *ledger.Refusal
	// Settle closes a reservation at what the call cost, an estimate when it was cut off; nil releases it.
	Settle(id string, cost *events.Cost, estimate bool)
	// Park says whether the run waits at the envelope a refusal names for a person, rather than failing.
	Park(refusal *ledger.Refusal, sentence string) bool
	// StopOnce records the run's budget stop and says whether this was the first.
	StopOnce(sentence string) bool
	// Check lets an output in when it meets the step's schema, giving it as the step keeps it.
	Check(output any) (any, error)
	// Sleep waits, or gives the context's error.
	Sleep(ctx context.Context, d time.Duration) error
	// Now is the run's clock.
	Now() time.Time
	// Text sends a piece of an attempt's streamed answer live, under its sequence number; it is never stored.
	Text(attemptID string, sequence int, text string)
}

const (
	defaultCallLimit = 60 * time.Second
	transientTries   = 2
	firstWait        = time.Second
	mostWait         = 30 * time.Second
	keyReason        = "reason"
)

// call is the attempts of one AI step across its models: their number, their summed cost, and the last reason.
type call struct {
	models   *Models
	step     Step
	host     Host
	attempts int
	spent    scope.Tally
	last     string
}

// Run walks the step's models in order. A model that refuses, or stays transient, gives way to the next; when every
// model is spent the step fails with every cost on it, so its fallback runs and nothing is dropped.
func Run(ctx context.Context, m *Models, step Step, host Host) store.StepResult {
	entries := m.Table.Entries(step.Model)
	if len(entries) == 0 {
		return failure(fmt.Errorf("step %s asks for the model %s, which .baori/models.json does not list, "+
			"so run baori build", step.Path, step.Model), 1)
	}
	c := &call{models: m, step: step, host: host, last: "no model was tried"}
	for _, entry := range entries {
		if res, ended := c.tryModel(ctx, entry); ended {
			return res
		}
	}
	return c.result(store.StepResult{
		Status: events.StatusFailed,
		Error: fmt.Sprintf("step %s: no model of %s gave a usable answer, the last as %s", step.Path, step.Model,
			c.last),
	})
}

func failure(err error, attempt int) store.StepResult {
	return store.StepResult{
		Status: events.StatusFailed, Attempt: attempt, Error: err.Error(), CutOff: errors.Is(err, context.Canceled),
	}
}

func (c *call) result(res store.StepResult) store.StepResult {
	res.Attempt = max(c.attempts, 1)
	res.Cost = c.spent.Total()
	return res
}

// turn is what one model's attempts carry: the schema error to quote, and how many were transient.
type turn struct {
	quote     string
	transient int
}

// tryModel makes the attempts one model gets: a schema-invalid answer is asked again once with its error quoted, a
// transient failure is tried again after its wait. It says whether the step ended here.
func (c *call) tryModel(ctx context.Context, entry models.Entry) (store.StepResult, bool) {
	t := &turn{}
	for {
		req := c.request(entry, t.quote)
		id := fmt.Sprintf("%s/%d", c.step.Path, c.attempts+1)
		if res, refused := c.authorize(entry, req, id); refused {
			return res, true
		}
		answer := c.attempt(ctx, entry, req, id)
		if ctx.Err() != nil {
			return c.result(failure(fmt.Errorf("step %s: %w", c.step.Path, ctx.Err()), c.attempts)), true
		}
		c.last = answer.Outcome
		if answer.Outcome == models.OutcomeAnswered {
			return c.result(store.StepResult{Status: events.StatusDone, Output: answer.Output}), true
		}
		again, err := c.again(ctx, answer, t)
		if err != nil {
			return c.result(failure(fmt.Errorf("step %s: %w", c.step.Path, err), c.attempts)), true
		}
		if !again {
			return store.StepResult{}, false
		}
	}
}

// again says whether the same model is asked again after an answer that did not do, waiting first when it was
// transient. A refusal never is.
func (c *call) again(ctx context.Context, answer models.Answer, t *turn) (bool, error) {
	switch answer.Outcome {
	case models.OutcomeInvalid:
		if t.quote != "" {
			return false, nil
		}
		t.quote = answer.Reason
		return true, nil
	case models.OutcomeTransient, models.OutcomeTimeout:
		t.transient++
		if t.transient >= transientTries {
			return false, nil
		}
		return true, c.host.Sleep(ctx, waitOf(answer, t.transient))
	default:
		return false, nil
	}
}

func waitOf(answer models.Answer, transient int) time.Duration {
	wait := answer.RetryAfter
	if wait <= 0 {
		wait = firstWait * time.Duration(transient)
	}
	return min(wait, mostWait)
}
