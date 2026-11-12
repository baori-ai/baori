package channels_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func cardsOf(sent []engine.CardSent) string {
	words := []string{}
	for _, one := range sent {
		words = append(words, one.Card)
	}
	return strings.Join(words, " ")
}

func TestAC10ACardLivesThroughProgressReplacementNudgesAndExpiry(t *testing.T) {
	service, _ := serviceOf(memory.New(), slack.NewFake(), &bytes.Buffer{})
	note := refundNote()
	note.Approval.Approvers, note.Approval.Count = []string{supportLead, "finance"}, 2
	steps := []struct {
		kind string
		edit func(*store.Approval)
		want string
	}{
		{engine.NoteRequested, func(*store.Approval) {}, postedCard},
		{
			engine.NoteAnswered, func(a *store.Approval) { a.Answers = []store.Answer{{By: saraName, Via: slackChannel}} },
			answeredCard,
		},
		{engine.NoteReopened, func(a *store.Approval) { a.Revision = 2 }, "posted voided"},
		{engine.NoteReminded, func(*store.Approval) {}, "reminded"},
		{engine.NoteEscalated, func(*store.Approval) {}, "escalated"},
		{engine.NoteEscalated, func(*store.Approval) {}, ""},
		{engine.NoteExpired, func(a *store.Approval) { a.Status = store.ApprovalExpired }, "expired"},
		{engine.NoteAnswered, func(a *store.Approval) { a.Status = store.ApprovalApproved }, ""},
	}
	for _, step := range steps {
		note.Kind = step.kind
		step.edit(&note.Approval)
		if got := cardsOf(service.Tell(note)); got != step.want {
			t.Errorf("%s: got %q, want %q", step.kind, got, step.want)
		}
	}
}

type flaky struct {
	*slack.Fake
}

func (flaky) Ephemeral(context.Context, string, string, string) error {
	return context.DeadlineExceeded
}

func TestAC40RepliesAreBoundedPerPersonAndAFailedOneIsLogged(t *testing.T) {
	logs := &bytes.Buffer{}
	st, fake := memory.New(), slack.NewFake()
	service, _ := serviceOf(st, flaky{fake}, logs)
	note := refundNote()
	_ = st.CreateApproval(note.Approval)
	service.Tell(note)
	d := service.Desk(&deskEngine{}, people{})
	for range 4 {
		d.Answer(recorder(), slackChannel, slack.Body(approve("U09")))
	}
	service.Wait()
	if got := strings.Count(logs.String(), "reason=timeout"); got != 3 {
		t.Errorf("got %d failed replies logged, want 3 of the 4 tried", got)
	}
}

func TestAC19EachFieldOfAChangeIsJudgedAlone(t *testing.T) {
	e := &deskEngine{}
	d := newDesk(t, e, people{})
	w := d.answer(slackChannel, channels.Press{
		Kind: channels.PressSubmit, User: saraUser, Approval: firstApproval, Revision: 1,
		Change: map[string]string{amountField: "-5", "orderId": "9", noteField: "ok"},
	})
	body := w.Body.String()
	for _, want := range []string{
		`"amount":"Give a number between zero`,
		`"orderId":"This field cannot be changed here."`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("got %s, want %s", body, want)
		}
	}
	d.service.Wait()
	if len(e.answers) != 0 || len(e.refusals) != 1 || e.refusals[0].Reason != changeRefused {
		t.Errorf("got %+v %+v, want one refusal and no answer", e.answers, e.refusals)
	}
}

func TestAC32TheModalOpensFromAPressOnAnOpenCard(t *testing.T) {
	e := &deskEngine{}
	d := newDesk(t, e, people{})
	d.answer(slackChannel, channels.Press{
		Kind: channels.PressChange, User: saraUser, Approval: firstApproval,
		Revision: 1, Trigger: "t9",
	})
	if sent := d.fake.Sent(); sent[len(sent)-1].Method != "views.open" {
		t.Errorf("got %+v, want the modal", sent[len(sent)-1])
	}
	d.answer(slackChannel, channels.Press{
		Kind: channels.PressSubmit, User: "U09", Approval: firstApproval, Revision: 1,
		Change: map[string]string{amountField: "100"},
	})
	d.service.Wait()
	if len(e.refusals) != 1 || e.refusals[0].Reason != "unmapped" {
		t.Errorf("got %+v, want the unmapped submit refused", e.refusals)
	}
	if _, body, ok := channels.New(channels.Options{
		Store: d.store, Drivers: map[string]channels.Driver{slackChannel: d.fake}, Clock: &stillClock{}, FakeSecret: "s",
	}).Desk(e, people{}).Fixture(slackChannel, channels.Press{
		Kind:     channels.PressSubmit,
		Approval: unknownApproval,
	}); !ok || len(body) == 0 {
		t.Error("got no fixture for an approval with no card")
	}
}

func TestAC26ASecondAnswerOfTheSamePersonIsARepeat(t *testing.T) {
	e := &deskEngine{answer: store.ErrAlreadyAnswered}
	d := newDesk(t, e, people{})
	if _, err := d.store.AnswerApproval(firstApproval, store.Answer{
		By: saraName, Decision: store.ApprovalApproved, Revision: 1,
		Slot: supportLead, At: time.Unix(1793714400, 0),
	}); err != nil {
		t.Fatal(err)
	}
	d.answer(slackChannel, approve(saraUser))
	d.service.Wait()
	if len(e.refusals) != 0 || !strings.Contains(string(d.fake.Sent()[len(d.fake.Sent())-1].Body),
		"already has its answer") {
		t.Errorf("got %+v, want no event and an already-answered reply", e.refusals)
	}
	d.answer(slackChannel, channels.Press{
		Kind: channels.PressChange, User: saraUser, Approval: firstApproval,
		Revision: 1,
	})
	d.service.Wait()
}
