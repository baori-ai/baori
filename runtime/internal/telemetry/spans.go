package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// builder turns one run's stored events into spans: the run, each step, each model attempt, each tool call and each
// approval from its request to its answer or its expiry.
type builder struct {
	run     store.Run
	capture bool
	spans   []Span
	open    map[string]int
	last    map[string]time.Time
}

// Spans maps one run's stored events to its trace, in the GenAI conventions, content kept only with capture on.
func Spans(run store.Run, stored []events.Event, capture bool) []Span {
	b := &builder{run: run, capture: capture, open: map[string]int{}, last: map[string]time.Time{}}
	b.add(Span{
		TraceID: run.TraceID, SpanID: run.RootSpan, Name: "invoke_agent " + run.Agent, Kind: kindInternal,
		Start: run.Created, End: run.Created, Attrs: []Attr{
			{Key: keyOperation, Value: "invoke_agent"},
			{Key: "gen_ai.agent.name", Value: run.Agent},
			{Key: "baori.run.id", Value: run.ID},
			{Key: "baori.run.mode", Value: run.Mode},
		},
	}, run.RootSpan)
	for _, event := range stored {
		b.read(event)
	}
	return gated(b.spans, capture)
}

func (b *builder) add(span Span, key string) {
	b.open[key] = len(b.spans)
	b.spans = append(b.spans, span)
}

func (b *builder) span(key string) *Span {
	at, ok := b.open[key]
	if !ok {
		return nil
	}
	return &b.spans[at]
}

func (b *builder) read(event events.Event) {
	at := event.Timestamp.Time
	if event.Trace != nil {
		defer func() { b.last[event.Trace.SpanID] = at }()
	}
	switch event.Type {
	case events.TypeRunStarted:
		b.spans[0].Start = at
		b.spans[0].Attrs = append(b.spans[0].Attrs, content(keyRunInput, event.Input)...)
	case events.TypeRunFinished, events.TypeRunError:
		b.finishRun(event)
	case events.TypeStepStarted:
		b.startStep(event)
	case events.TypeStepFinished:
		b.finishStep(event)
	case events.TypeCustom:
		b.custom(event)
	}
	b.spans[0].End = at
}

func (b *builder) finishRun(event events.Event) {
	root := &b.spans[0]
	outcome := event.Outcome
	if event.Type == events.TypeRunError {
		outcome = events.OutcomeFailed
	}
	root.Attrs = append(root.Attrs, Attr{Key: "baori.run.outcome", Value: outcome})
	if outcome == events.OutcomeFailed {
		root.Failed, root.Error = true, event.Code
	}
}

func parentOf(trace *events.Trace, root string) string {
	if trace == nil || trace.ParentSpanID == "" {
		return root
	}
	return trace.ParentSpanID
}

func (b *builder) startStep(event events.Event) {
	if event.Trace == nil || event.Step == nil {
		return
	}
	at := event.Timestamp.Time
	b.add(Span{
		TraceID: b.run.TraceID, SpanID: event.Trace.SpanID, Parent: parentOf(event.Trace, b.run.RootSpan),
		Name: "baori.step " + event.Step.Path, Kind: kindInternal, Start: at, End: at,
		Attrs: []Attr{{Key: "baori.step.path", Value: event.Step.Path}, {Key: "baori.step.kind", Value: event.Step.Kind}},
	}, event.Trace.SpanID)
}

func (b *builder) finishStep(event events.Event) {
	if event.Trace == nil {
		return
	}
	step := b.span(event.Trace.SpanID)
	if step == nil {
		return
	}
	step.End = event.Timestamp.Time
	step.Attrs = append(step.Attrs, Attr{Key: "baori.step.status", Value: event.Status})
	step.Attrs = append(step.Attrs, content(keyStepOutput, event.Output)...)
	if event.Status == events.StatusFailed {
		step.Failed, step.Error = true, event.Code
	}
}

// spanID is a span id of its own for a span the events carry none for, fixed by the run and the event's place.
func spanID(runID string, seq int) string {
	sum := sha256.Sum256([]byte(runID + "#" + strconv.Itoa(seq)))
	return hex.EncodeToString(sum[:8])
}

// child is a span under the step an event belongs to, from the last thing that step did to the event itself.
func (b *builder) child(event events.Event, name string, kind int) Span {
	parent, start := b.run.RootSpan, event.Timestamp.Time
	if event.Trace != nil {
		parent = event.Trace.SpanID
		if last, ok := b.last[parent]; ok {
			start = last
		}
	}
	return Span{
		TraceID: b.run.TraceID, SpanID: spanID(b.run.ID, event.Seq), Parent: parent, Name: name, Kind: kind,
		Start: start, End: event.Timestamp.Time,
	}
}

func text(value map[string]any, key string) string {
	found, _ := value[key].(string)
	return found
}

func number(value any, key string) int {
	held, _ := value.(map[string]any)
	switch typed := held[key].(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	}
	return 0
}

func providerAndModel(id string) (string, string) {
	provider, model, found := strings.Cut(id, ":")
	if !found {
		return "", id
	}
	return provider, model
}
