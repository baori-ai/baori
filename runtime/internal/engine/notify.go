package engine

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (r *runner) runNotify(ctx context.Context, a at) store.StepResult {
	preview := ""
	res := r.retrying(ctx, a, func(ctx context.Context, attempt int) (store.StepResult, error) {
		answer, err := r.execute(ctx, a, try{attempt: attempt})
		preview = answer.Preview
		return store.StepResult{Status: events.StatusDone}, err
	})
	if res.Status != events.StatusDone {
		return res
	}
	text := a.step.Text
	if text == "" {
		text = preview
	}
	sent := r.tellChannels(a, a.step.Via, text)
	res.Output = map[string]any{"sent": sent}
	return res
}

// tellChannels writes one outbox message per channel and emits notify.sent for each.
func (r *runner) tellChannels(a at, via map[string]any, text string) []any {
	sent := make([]any, 0, len(via))
	for _, channel := range r.saveOutbox(via, a.path, text) {
		to, _ := via[channel].(string)
		r.custom(a, events.NameNotifySent, map[string]any{
			keyStep: ref(a), "channel": channel, "to": to, "preview": text, "outbox": true,
		})
		sent = append(sent, channel)
	}
	return sent
}
