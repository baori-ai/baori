package engine_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC132APrivateNoteHoldsNoSentenceAndTheFirstReplyTheCustomerReadsDoes(t *testing.T) {
	inBubble(t, func(b *bench) {
		const unmarked, noted = "unmarked", "th_noted"
		c := aiChannels(t)[6]
		onChannelEngine(b, c)
		b.stub.On(unmarked, mapsTo(commentOf(35436, aiHello)))
		b.stub.On(sayFirst, mapsTo(commentOf(35436, aiHello, false)))
		b.stub.On(sayNext, mapsTo(commentOf(35436, aiHello, true)))
		text := aiPlan(c, aiOn, aiStep(unmarked, c), aiStep(sayFirst, c), aiStep(sayNext, c))
		for range 2 {
			expect(t, "status", b.status(b.talk(text, aiThread)), store.RunCompleted)
		}
		b.talk(aiPlan(c, aiOn, aiStep(sayFirst, c)), noted)
		b.talk(aiPlan(c, aiOn, aiStep(sayNext, c)), noted)
		opened := aiSentence + "\n\n" + aiHello
		expect(t, "notes", asText(t, wordsSent(b, sayFirst, c.Field)), asText(t, []string{aiHello, aiHello, aiHello}))
		expect(t, "unmarked notes", asText(t, wordsSent(b, unmarked, c.Field)), asText(t, []string{aiHello, aiHello}))
		expect(t, "replies", asText(t, wordsSent(b, sayNext, c.Field)), asText(t, []string{opened, aiHello, opened}))
	})
}

func TestAC135AMessageTooLongWithTheSentenceFailsBeforeAPersonIsAskedAndSaysWhy(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[2]
		onChannelEngine(b, c)
		long := maps.Clone(c.Input)
		long[c.Field] = strings.Repeat("a", 1590)
		b.stub.On(sayFirst, mapsTo(long))
		for fails, steps := range map[string][]string{
			"ask": {deskAsk(sayFirst), aiStep(sayFirst, c)}, sayFirst: {aiStep(sayFirst, c)},
		} {
			failed := b.stepResult(b.talk(aiPlan(c, aiOn, steps...), ""), fails)
			expect(t, "the step "+fails, failed.Status, events.StatusFailed)
			for _, words := range []string{"1626 characters", aiSentence, "takes 1600"} {
				if !strings.Contains(failed.Error, words) {
					t.Errorf("the step %s says %q, want %q", fails, failed.Error, words)
				}
			}
		}
		if asked, err := b.store.PendingApprovals(); err != nil || len(asked) != 0 {
			t.Errorf("a person was asked: %v, %v", asked, err)
		}
		expect(t, "messages sent", len(wordsSent(b, sayFirst, c.Field)), 0)
	})
}
