package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

const (
	defaultCallLimit = 60 * time.Second
	transientTries   = 2
	firstWait        = time.Second
	mostWait         = 30 * time.Second
)

// modelRun is the attempts of one AI step across its models: their number, their summed cost, and the last reason.
type modelRun struct {
	attempts int
	spent    scope.Tally
	last     string
}

// runModel walks the step's models in order. A model that refuses, or stays transient, gives way to the next; when
// every model is spent the step fails with every cost on it, so its fallback runs and nothing is dropped.
func (r *runner) runModel(ctx context.Context, a at) store.StepResult {
	entries := r.e.options.Models.Table.Entries(a.step.Model)
	if len(entries) == 0 {
		return failureOf(fmt.Errorf("step %s asks for the model %s, which .baori/models.json does not list, "+
			"so run baori build", a.path, a.step.Model), 1)
	}
	run := &modelRun{last: "no model was tried"}
	for _, entry := range entries {
		if res, ended := r.tryModel(ctx, a, entry, run); ended {
			return res
		}
	}
	return run.result(store.StepResult{
		Status: events.StatusFailed,
		Error: fmt.Sprintf("step %s: no model of %s gave a usable answer, the last as %s", a.path, a.step.Model,
			run.last),
	})
}

func (m *modelRun) result(res store.StepResult) store.StepResult {
	res.Attempt = max(m.attempts, 1)
	res.Cost = m.spent.Total()
	return res
}

// modelTurn is what one model's attempts carry: the schema error to quote, and how many were transient.
type modelTurn struct {
	quote     string
	transient int
}

// tryModel makes the attempts one model gets: a schema-invalid answer is asked again once with its error quoted, a
// transient failure is tried again after its wait. It says whether the step ended here.
func (r *runner) tryModel(ctx context.Context, a at, entry models.Entry, run *modelRun) (store.StepResult, bool) {
	turn := &modelTurn{}
	for {
		if res, refused := r.authorizeModel(a, entry, run); refused {
			return res, true
		}
		answer := r.attempt(ctx, a, entry, turn.quote, run)
		if ctx.Err() != nil {
			return run.result(failureOf(fmt.Errorf("step %s: %w", a.path, ctx.Err()), run.attempts)), true
		}
		run.last = answer.Outcome
		if answer.Outcome == models.OutcomeAnswered {
			return run.result(store.StepResult{Status: events.StatusDone, Output: answer.Output}), true
		}
		again, err := r.again(ctx, answer, turn)
		if err != nil {
			return run.result(failureOf(fmt.Errorf("step %s: %w", a.path, err), run.attempts)), true
		}
		if !again {
			return store.StepResult{}, false
		}
	}
}

// again says whether the same model is asked again after an answer that did not do, waiting first when it was
// transient. A refusal never is.
func (r *runner) again(ctx context.Context, answer models.Answer, turn *modelTurn) (bool, error) {
	switch answer.Outcome {
	case models.OutcomeInvalid:
		if turn.quote != "" {
			return false, nil
		}
		turn.quote = answer.Reason
		return true, nil
	case models.OutcomeTransient, models.OutcomeTimeout:
		turn.transient++
		if turn.transient >= transientTries {
			return false, nil
		}
		return true, r.e.options.Clock.Sleep(ctx, waitOf(answer, turn.transient))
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

// attempt makes one call within the time limit, prices it, checks the answer against the step's output schema and
// emits model.attempt. A call cut at its limit counts the most it could have cost, marked as an estimate.
func (r *runner) attempt(ctx context.Context, a at, entry models.Entry, quote string, run *modelRun) models.Answer {
	req := models.Request{
		Model: entry.Model, Prompt: r.e.options.Models.Table.Prompt(a.step.Step), Input: a.input,
		Schema: a.step.Output, MaxTokens: entry.MaxTokens, Quote: quote,
	}
	bounded, cancel := context.WithTimeout(ctx, r.callLimit(a))
	answer := r.e.options.Models.Callers[entry.Connection].Call(bounded, req)
	if errors.Is(bounded.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		answer = models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call ran past its time limit"}
	}
	cancel()
	cost, estimate := entry.Cost(answer.TokensIn, answer.TokensOut), false
	if answer.Outcome == models.OutcomeTimeout {
		cost, estimate = entry.Cost(models.MostTokensIn(req), entry.MaxTokens), true
	}
	answer = r.checked(a, answer)
	run.attempts++
	run.spent.Add(cost)
	value := map[string]any{
		keyStep: ref(a), "model": a.step.Model, "modelId": entry.ID(), "connection": entry.Connection,
		"attempt": run.attempts, "outcome": answer.Outcome, "cost": cost, "estimate": estimate,
	}
	if answer.RequestID != "" {
		value["requestId"] = answer.RequestID
	}
	if answer.Reason != "" {
		value[keyReason] = answer.Reason
	}
	r.custom(a, events.NameModelAttempt, value)
	return answer
}

func (r *runner) callLimit(a at) time.Duration {
	if limit := timeoutOf(a.step); limit > 0 {
		return limit
	}
	if r.e.options.Models.Limit > 0 {
		return r.e.options.Models.Limit
	}
	return defaultCallLimit
}

// checked lets an answer into the run only when it meets the step's output schema; otherwise it is invalid, with
// only the schema's own sentence as its reason.
func (r *runner) checked(a at, answer models.Answer) models.Answer {
	if answer.Outcome != models.OutcomeAnswered {
		return answer
	}
	err := checkAgainst(a.step.Output, answer.Output)
	if err == nil {
		output, unwrapErr := unwrapOutput(a.step, answer.Output)
		if unwrapErr == nil {
			answer.Output = output
			return answer
		}
		err = unwrapErr
	}
	answer.Outcome = models.OutcomeInvalid
	answer.Output = nil
	answer.Reason = strings.TrimPrefix(err.Error(), ErrInput.Error()+": ")
	return answer
}
