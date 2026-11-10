package modelcall

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
)

// request is the call an attempt makes of a model, quoting the schema error of the answer before it on a retry.
func (c *call) request(entry models.Entry, quote string) models.Request {
	return models.Request{
		Model: entry.Model, Prompt: c.models.Table.Prompt(c.step.Name), Input: c.step.Input,
		Schema: c.step.Schema, MaxTokens: entry.MaxTokens, Quote: quote,
	}
}

// attempt makes one reserved call within the time limit, prices it, settles its reservation, checks the answer
// against the step's output schema and emits model.attempt. A call cut at its limit counts the most it could have
// cost, marked as an estimate.
func (c *call) attempt(ctx context.Context, entry models.Entry, req models.Request, id string) models.Answer {
	bounded, cancel := context.WithTimeout(ctx, c.callLimit())
	var stream *merger
	if c.step.Stream {
		stream = &merger{host: c.host, id: id}
		req.OnText = stream.add
	}
	answer := c.models.Callers[entry.Connection].Call(bounded, req)
	if stream != nil {
		stream.flush()
	}
	if errors.Is(bounded.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		answer = models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call ran past its time limit"}
	}
	cancel()
	cost, estimate := entry.Priced(answer), answer.Estimate
	if answer.Outcome == models.OutcomeTimeout {
		cost, estimate = entry.MostCost(req), true
	}
	c.settle(id, answer, cost, estimate)
	answer = c.checked(answer)
	c.attempts++
	c.spent.Add(cost)
	value := map[string]any{
		"model": c.step.Model, "modelId": entry.ID(), "connection": entry.Connection,
		"attempt": c.attempts, "outcome": answer.Outcome, "cost": cost, "estimate": estimate,
	}
	if answer.RequestID != "" {
		value["requestId"] = answer.RequestID
	}
	if answer.Reason != "" {
		value[keyReason] = answer.Reason
	}
	c.host.Emit(events.NameModelAttempt, value)
	return answer
}

func (c *call) callLimit() time.Duration {
	if c.step.Limit > 0 {
		return c.step.Limit
	}
	if c.models.Limit > 0 {
		return c.models.Limit
	}
	return defaultCallLimit
}

// checked lets an answer into the run only when it meets the step's output schema; otherwise it is invalid, with
// only the schema's own sentence as its reason.
func (c *call) checked(answer models.Answer) models.Answer {
	if answer.Outcome != models.OutcomeAnswered {
		return answer
	}
	output, err := c.host.Check(answer.Output)
	if err == nil {
		answer.Output = output
		return answer
	}
	answer.Outcome = models.OutcomeInvalid
	answer.Output = nil
	answer.Reason = err.Error()
	return answer
}
