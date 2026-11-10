package modelcall

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
)

// attempt makes one call within the time limit, prices it, checks the answer against the step's output schema and
// emits model.attempt. A call cut at its limit counts the most it could have cost, marked as an estimate.
func (c *call) attempt(ctx context.Context, entry models.Entry, quote string) models.Answer {
	req := models.Request{
		Model: entry.Model, Prompt: c.models.Table.Prompt(c.step.Name), Input: c.step.Input,
		Schema: c.step.Schema, MaxTokens: entry.MaxTokens, Quote: quote,
	}
	bounded, cancel := context.WithTimeout(ctx, c.callLimit())
	answer := c.models.Callers[entry.Connection].Call(bounded, req)
	if errors.Is(bounded.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		answer = models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call ran past its time limit"}
	}
	cancel()
	cost, estimate := entry.Cost(answer.TokensIn, answer.TokensOut), false
	if answer.Outcome == models.OutcomeTimeout {
		cost, estimate = entry.Cost(models.MostTokensIn(req), entry.MaxTokens), true
	}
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
