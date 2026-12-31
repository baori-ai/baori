package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	aiSentence = "This is an AI agent, not a person."
	aiOn       = `,"manifest":{"job":"Answer.","disclosure":{"on":true,"sentence":"` + aiSentence + `"}}`
	aiThread   = "th_customer"
	aiHello    = "Hello."
	sayFirst   = "first"
	sayNext    = "second"
)

// aiChannel is one way a message reaches a person: its tool as the build made it, an input and where its words are.
type aiChannel struct {
	Name  string         `json:"name"`
	File  string         `json:"file"`
	Tool  string         `json:"tool"`
	Field string         `json:"field"`
	Opens string         `json:"opens"`
	Input map[string]any `json:"input"`
}

const aiChannelTable = `[
{"name":"email","file":"email","tool":"mail/send-mail","field":"body","opens":"This is an AI agent, not a person.",
 "input":{"from":"sales@example.com","to":["robin@example.com"],"subject":"Prices","body":"Hello."}},
{"name":"slack","file":"first-party","tool":"slack/post-message","field":"text",
 "opens":"This is an AI agent, not a person.","input":{"channel":"C0123456789","text":"Hello."}},
{"name":"twilio","file":"twilio","tool":"twilio/send-sms","field":"Body","opens":"This is an AI agent, not a person.",
 "input":{"AccountSid":"AC00000000000000000000000000000000","To":"+15005550006","From":"+15005550006","Body":"Hello."}},
{"name":"whatsapp","file":"whatsapp","tool":"whatsapp/send-text","field":"text.body",
 "opens":"This is an AI agent, not a person.",
 "input":{"phone_number_id":"106540352242922","to":"16315551181","text":{"body":"Hello."}}},
{"name":"telegram in MarkdownV2","file":"telegram","tool":"telegram/send-message","field":"text",
 "opens":"This is an AI agent, not a person\\.",
 "input":{"chat_id":"1111111","text":"Hello.","parse_mode":"MarkdownV2"}},
{"name":"telegram in HTML","file":"telegram","tool":"telegram/send-message","field":"text",
 "opens":"This is an AI agent, not a person.","input":{"chat_id":"1111111","text":"Hello.","parse_mode":"HTML"}},
{"name":"zendesk","file":"zendesk","tool":"zendesk-tickets/add-comment","field":"ticket.comment.body",
 "opens":"This is an AI agent, not a person.",
 "input":{"ticket_id":35436,"ticket":{"comment":{"body":"Hello.","public":true}}}}
]`

func aiChannels(t *testing.T) []aiChannel {
	t.Helper()
	var found []aiChannel
	if err := json.Unmarshal([]byte(aiChannelTable), &found); err != nil {
		t.Fatal(err)
	}
	return found
}

func aiStep(id string, c aiChannel) string {
	connection, _, _ := strings.Cut(c.Tool, "/")
	return `{"id":"` + id + `","kind":"tool","tool":"` + c.Tool + `","access":"write","connection":"` + connection +
		`","service":"` + connection + `"}`
}

func aiPlan(c aiChannel, manifest string, steps ...string) string {
	connection, _, _ := strings.Cut(c.Tool, "/")
	return `{"plan":1,"agent":"desk","version":"1.0.0","input":{},"connections":["` + connection + `:write"]` + manifest +
		`,"steps":[` + strings.Join(steps, ",") + `]}`
}

// onChannelEngine is an engine on fakes holding the tools of a channel exactly as the build makes them.
func onChannelEngine(b *bench, c aiChannel) {
	b.t.Helper()
	tools, err := connections.LoadTools("../connector/testdata/" + c.File + "-tools.json")
	if err != nil {
		b.t.Fatal(err)
	}
	connection, _, _ := strings.Cut(c.Tool, "/")
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		connection: {Driver: "fakes"},
	}}
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids, Connections: table, Tools: tools,
		Logger: discardLogger(), Approvers: approverstest.Shop(),
	})
}

func (b *bench) talk(text, thread string) string {
	b.t.Helper()
	runID, err := b.engine.Start(engine.StartRequest{
		Plan: decodePlan(b.t, text), Input: map[string]any{}, ThreadID: thread,
	})
	if err != nil {
		b.t.Fatalf("starting the run: %v", err)
	}
	b.engine.Wait()
	return runID
}

// wordsSent gives the words of every message sent at a path, in the order they left.
func wordsSent(b *bench, path, field string) []string {
	b.t.Helper()
	found := []string{}
	for _, call := range b.stub.CallsTo(workertest.EndpointExecute, path) {
		var sent struct {
			Input map[string]any `json:"input"`
		}
		if err := json.Unmarshal(call.Raw, &sent); err != nil {
			b.t.Fatal(err)
		}
		text, _ := bind.At(sent.Input, field)
		found = append(found, text.(string))
	}
	return found
}

func (b *bench) disclosed(runID string) string {
	b.t.Helper()
	run, _, err := b.store.LoadRun(runID)
	if err != nil {
		b.t.Fatal(err)
	}
	return run.Disclosure
}

func TestAC132TheFirstMessageOfAConversationOpensWithTheSentenceOnceInEachChannel(t *testing.T) {
	for _, c := range aiChannels(t) {
		t.Run(c.Name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				onChannelEngine(b, c)
				b.stub.On(sayFirst, mapsTo(c.Input))
				b.stub.On(sayNext, mapsTo(c.Input))
				text := aiPlan(c, aiOn, aiStep(sayFirst, c), aiStep(sayNext, c))
				for _, thread := range []string{aiThread, aiThread, "", ""} {
					runID := b.talk(text, thread)
					expect(t, "status", b.status(runID), store.RunCompleted)
				}
				opened := c.Opens + "\n\n" + aiHello
				expect(t, "first messages", asText(t, wordsSent(b, sayFirst, c.Field)),
					asText(t, []string{opened, aiHello, opened, opened}))
				expect(t, "second messages", asText(t, wordsSent(b, sayNext, c.Field)),
					asText(t, []string{aiHello, aiHello, aiHello, aiHello}))
			})
		})
	}
}

func TestAC132AnotherPersonInTheSameConversationIsToldAndAnAgentThatIsOffTellsNobody(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[0]
		onChannelEngine(b, c)
		b.stub.On(sayFirst, mapsTo(c.Input))
		b.stub.On(sayNext, mapsTo(mlInput("sam@example.com", "Prices", aiHello)))
		b.talk(aiPlan(c, aiOn, aiStep(sayFirst, c), aiStep(sayNext, c)), aiThread)
		expect(t, "the other person", wordsSent(b, sayNext, c.Field)[0], aiSentence+"\n\n"+aiHello)
		for _, off := range []string{"", `,"manifest":{"job":"Answer.","disclosure":{"on":false}}`} {
			runID := b.talk(aiPlan(c, off, aiStep(sayFirst, c)), "")
			expect(t, "an agent that is off", slices.Max(wordsSent(b, sayFirst, c.Field)[1:]), aiHello)
			expect(t, "its run", b.disclosed(runID), "")
		}
	})
}

func TestAC132TheRunCarriesTheSentenceForTheCallingAppOnceAConversation(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[0]
		onChannelEngine(b, c)
		b.stub.On(sayFirst, mapsTo(c.Input))
		text := aiPlan(c, aiOn, aiStep(sayFirst, c))
		first := b.talk(text, aiThread)
		expect(t, "the first run", b.disclosed(first), aiSentence)
		expect(t, "its start event", b.events(first)[0].Disclosure, aiSentence)
		b.expectValidStream(first)
		expect(t, "the second run", b.disclosed(b.talk(text, aiThread)), "")
		expect(t, "the first run read again", b.disclosed(first), aiSentence)
		expect(t, "a run that names no conversation", b.disclosed(b.talk(text, "")), aiSentence)
	})
}

func TestAC133AFirstMessageThatFailedToSendStillHoldsTheSentenceWhenItIsSentAgain(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[0]
		onChannelEngine(b, c)
		failing := mapsTo(c.Input)
		failing.Execute = func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: "the mail server refused the message"}
		}
		b.stub.On(sayFirst, failing)
		text := aiPlan(c, aiOn, aiStep(sayFirst, c))
		failed := b.talk(text, aiThread)
		expect(t, "the failed run", b.status(failed), store.RunFailed)
		b.stub.On(sayFirst, mapsTo(c.Input))
		again := b.talk(text, aiThread)
		expect(t, "the run after it", b.status(again), store.RunCompleted)
		expect(t, "its disclosure", b.disclosed(again), aiSentence)
		opened := aiSentence + "\n\n" + aiHello
		expect(t, "messages", asText(t, wordsSent(b, sayFirst, c.Field)), asText(t, []string{opened, opened}))
	})
}

func TestAC133ARunResumedAfterItsFirstMessageDoesNotRepeatTheSentence(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[0]
		onChannelEngine(b, c)
		b.stub.On(sayFirst, mapsTo(c.Input))
		b.stub.On(sayNext, mapsTo(c.Input))
		runID := b.talk(aiPlan(c, aiOn, aiStep(sayFirst, c), deskAsk(sayNext), aiStep(sayNext, c)), aiThread)
		expect(t, "status at the approval", b.status(runID), store.RunWaiting)
		approval := pendingApproval(b)
		onChannelEngine(b, c)
		b.answer(approval.ID, approveWith(nil))
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "first", asText(t, wordsSent(b, sayFirst, c.Field)), asText(t, []string{aiSentence + "\n\n" + aiHello}))
		expect(t, "second", asText(t, wordsSent(b, sayNext, c.Field)), asText(t, []string{aiHello}))
	})
}

// approvedMessage runs the one message of a conversation to its approval.
func approvedMessage(b *bench, c aiChannel, change string) (string, store.Approval) {
	b.t.Helper()
	onChannelEngine(b, c)
	b.stub.On(sayFirst, mapsTo(c.Input))
	ask := strings.Replace(deskAsk(sayFirst), `"count":1`, `"count":1`+change, 1)
	runID := b.talk(aiPlan(c, aiOn, ask, aiStep(sayFirst, c)), aiThread)
	expect(b.t, "status at the approval", b.status(runID), store.RunWaiting)
	return runID, pendingApproval(b)
}

func TestAC135AnApproverSeesTheSentenceAndTheSentBytesAreTheApprovedOnes(t *testing.T) {
	for _, c := range aiChannels(t) {
		t.Run(c.Name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID, approval := approvedMessage(b, c, "")
				proposed, _ := bind.At(approval.Proposed, c.Field)
				expect(t, "the message shown", proposed.(string), c.Opens+"\n\n"+aiHello)
				rows := approval.Shows[connections.AddresseesKey].([]any)
				expect(t, "the last row of the card", asText(t, rows[len(rows)-1]),
					asText(t, map[string]any{"label": "Message starts with", "names": []any{}, textKey: aiSentence}))
				b.answer(approval.ID, approveWith(nil))
				b.engine.Wait()
				expect(t, "status", b.status(runID), store.RunCompleted)
				sent, err := bind.Digest(b.stepResult(runID, sayFirst).Input)
				if err != nil {
					t.Fatal(err)
				}
				expect(t, "the digest of what was sent", sent, approval.Digest)
				expect(t, "the words sent", wordsSent(b, sayFirst, c.Field)[0], proposed.(string))
			})
		})
	}
}

func TestAC135AnApprovedMessageKeepsItsWordsWhenAnotherRunToldThePersonMeanwhile(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[0]
		runID, approval := approvedMessage(b, c, "")
		b.stub.On(sayNext, mapsTo(c.Input))
		b.talk(aiPlan(c, aiOn, aiStep(sayNext, c)), aiThread)
		b.answer(approval.ID, approveWith(nil))
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "the words sent", wordsSent(b, sayFirst, c.Field)[0], aiSentence+"\n\n"+aiHello)
	})
}

func TestAC135AnApproverMayRewordTheMessageButNotTakeTheSentenceOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		c := aiChannels(t)[0]
		_, approval := approvedMessage(b, c, `,"canChange":["body"],"changeKinds":{"body":"text"}`)
		_, err := b.engine.Answer(approval.ID, approveWith(map[string]any{c.Field: "Hi there."}))
		if !errors.Is(err, store.ErrNotChangeable) || !strings.Contains(err.Error(), aiSentence) {
			t.Fatalf("a change without the sentence gave %v", err)
		}
		reworded := aiSentence + "\n\nHi there."
		b.stub.On(sayFirst, mapsTo(mlInput("robin@example.com", "Prices", "Hi there.")))
		b.answer(approval.ID, approveWith(map[string]any{c.Field: reworded}))
		b.engine.Wait()
		expect(t, "the words sent", asText(t, wordsSent(b, sayFirst, c.Field)), asText(t, []string{reworded}))
	})
}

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
