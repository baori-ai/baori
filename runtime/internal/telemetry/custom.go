package telemetry

import (
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/events"
)

const (
	keyApproval = "approvalId"
	keyOutcome  = "outcome"
)

func (b *builder) custom(event events.Event) {
	switch event.Name {
	case events.NameModelAttempt:
		b.modelAttempt(event)
	case events.NameConnectorCalled:
		b.toolCall(event)
	case events.NameApprovalRequested:
		b.approvalRequested(event)
	case events.NameApprovalAnswered, events.NameApprovalExpired, events.NameApprovalSkipped:
		b.approvalEnded(event)
	}
}

// costOf reads a stored cost, whether it was kept as the type itself or read back from JSON.
func costOf(value any) events.Cost {
	var cost events.Cost
	if data, err := json.Marshal(value); err == nil {
		_ = json.Unmarshal(data, &cost)
	}
	return cost
}

func (b *builder) modelAttempt(event events.Event) {
	provider, model := providerAndModel(text(event.Value, "modelId"))
	span := b.child(event, "chat "+model, kindClient)
	cost := costOf(event.Value["cost"])
	outcome := text(event.Value, keyOutcome)
	estimate, _ := event.Value["estimate"].(bool)
	span.Attrs = []Attr{
		{Key: keyOperation, Value: "chat"},
		{Key: "gen_ai.provider.name", Value: provider},
		{Key: "gen_ai.request.model", Value: model},
		{Key: "gen_ai.usage.input_tokens", Value: cost.TokensIn},
		{Key: "gen_ai.usage.output_tokens", Value: cost.TokensOut},
		{Key: "baori.model.outcome", Value: outcome},
		{Key: "baori.model.attempt", Value: number(event.Value, "attempt")},
		{Key: "baori.cost.estimate", Value: estimate},
		{Key: keyConnection, Value: text(event.Value, "connection")},
	}
	if cost.Money != nil {
		span.Attrs = append(span.Attrs, Attr{Key: "baori.cost.amount", Value: cost.Money.Amount},
			Attr{Key: "baori.cost.currency", Value: cost.Money.Currency})
	}
	if outcome != "answered" {
		span.Failed, span.Error = true, "model-"+outcome
	}
	b.spans = append(b.spans, span)
}

func (b *builder) toolCall(event events.Event) {
	tool := text(event.Value, "tool")
	span := b.child(event, "execute_tool "+tool, kindClient)
	outcome := text(event.Value, keyOutcome)
	span.Attrs = []Attr{
		{Key: keyOperation, Value: "execute_tool"},
		{Key: "gen_ai.tool.name", Value: tool},
		{Key: "gen_ai.tool.type", Value: "function"},
		{Key: "baori.tool.outcome", Value: outcome},
		{Key: "baori.tool.access", Value: text(event.Value, "access")},
		{Key: keyConnection, Value: text(event.Value, "connection")},
	}
	if outcome != "executed" {
		span.Failed, span.Error = true, "tool-"+outcome
	}
	b.spans = append(b.spans, span)
}

func (b *builder) approvalRequested(event events.Event) {
	id := text(event.Value, keyApproval)
	span := b.child(event, "baori.approval", kindInternal)
	span.Start = event.Timestamp.Time
	span.Attrs = []Attr{{Key: "baori.approval.id", Value: id}}
	b.add(span, "approval:"+id)
}

func (b *builder) approvalEnded(event events.Event) {
	approval := b.span("approval:" + text(event.Value, keyApproval))
	if approval == nil {
		return
	}
	approval.End = event.Timestamp.Time
	outcome := text(event.Value, "decision")
	if event.Name != events.NameApprovalAnswered {
		outcome = event.Name
	}
	approval.Attrs = append(approval.Attrs[:1], Attr{Key: "baori.approval.outcome", Value: outcome})
}
