package channels_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

type deskEngine struct {
	mu       sync.Mutex
	answer   error
	hold     chan struct{}
	answers  []engine.Verified
	refusals []engine.Refusal
	refuse   error
}

func (e *deskEngine) AnswerVerified(_ string, verified engine.Verified) (store.Approval, error) {
	if e.hold != nil {
		<-e.hold
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.answers = append(e.answers, verified)
	return store.Approval{}, e.answer
}

func (e *deskEngine) RefuseAnswer(_ string, refusal engine.Refusal) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.refusals = append(e.refusals, refusal)
	return e.refuse
}

type people struct {
	err error
}

func (p people) Lookup(_, user string) (approvers.Identity, bool, error) {
	return approvers.Identity{Name: saraName, Roles: []string{supportLead}}, user == saraUser, p.err
}

type desk struct {
	service *channels.Service
	desk    *channels.Desk
	engine  *deskEngine
	store   *memory.Store
	fake    *slack.Fake
	logs    *bytes.Buffer
}

func newDesk(t *testing.T, e *deskEngine, lookup channels.People) desk {
	t.Helper()
	st, fake, logs := memory.New(), slack.NewFake(), &bytes.Buffer{}
	service, _ := serviceOf(st, fake, logs)
	note := refundNote()
	if err := st.CreateApproval(note.Approval); err != nil {
		t.Fatal(err)
	}
	service.Tell(note)
	return desk{service: service, desk: service.Desk(e, lookup), engine: e, store: st, fake: fake, logs: logs}
}

func (d desk) answer(connection string, press channels.Press) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	d.desk.Answer(w, connection, slack.Body(press))
	return w
}

func approve(user string) channels.Press {
	return channels.Press{
		Kind: channels.PressApprove, User: user, Approval: firstApproval, Revision: 1,
		Ref: "C0FAKE:1793714400.000001",
	}
}

func TestAC14TheAcknowledgementComesBeforeTheEngineAnswers(t *testing.T) {
	e := &deskEngine{hold: make(chan struct{})}
	d := newDesk(t, e, people{})
	w := d.answer(slackChannel, approve(saraUser))
	if w.Code != http.StatusOK || len(e.answers) != 0 {
		t.Fatalf("got %d with %d answers, want 200 before any answer", w.Code, len(e.answers))
	}
	close(e.hold)
	d.service.Wait()
	if len(e.answers) != 1 || e.answers[0].Identity.Name != saraName || e.answers[0].Answer.Via != slackChannel {
		t.Errorf("got %+v, want sara's answer through slack after the acknowledgement", e.answers)
	}
}

func TestEveryEngineRefusalHasItsReason(t *testing.T) {
	cases := map[error]string{
		engine.ErrHighRisk: "high-risk", approvers.ErrIneligible: "ineligible", approvers.ErrStarter: "starter",
		store.ErrApprovalExpired: "late", store.ErrStaleRevision: "replaced", store.ErrNotChangeable: changeRefused,
		store.ErrRaised: changeRefused, store.ErrAlreadyAnswered: answeredCard, errors.New("other"): answeredCard,
	}
	for err, reason := range cases {
		e := &deskEngine{answer: err, refuse: errors.New("down")}
		d := newDesk(t, e, people{err: errors.New("unreadable")})
		d.answer(slackChannel, approve(saraUser))
		d.service.Wait()
		if len(e.refusals) != 1 || e.refusals[0].Reason != reason || e.refusals[0].Identity != saraName {
			t.Errorf("%v: got %+v, want %s", err, e.refusals, reason)
		}
		if !strings.Contains(d.logs.String(), "could not be recorded") || !strings.Contains(d.logs.String(),
			"could not be read") {
			t.Errorf("got %s, want the failures logged", d.logs)
		}
	}
}

func TestADeskAnswersWhatIsNoPressWithNothing(t *testing.T) {
	e := &deskEngine{}
	d := newDesk(t, e, people{})
	if w := d.answer("teams", approve(saraUser)); w.Code != http.StatusNotFound {
		t.Errorf("got %d, want 404 for a connection with no channel", w.Code)
	}
	w := httptest.NewRecorder()
	d.desk.Answer(w, slackChannel, []byte("payload=%7B%7D"))
	d.service.Wait()
	if w.Code != http.StatusOK || len(e.answers)+len(e.refusals) != 0 {
		t.Errorf("got %d, want 200 and nothing done", w.Code)
	}
}

func TestAC19ASubmitIsReadAsTheTypeItChanges(t *testing.T) {
	e := &deskEngine{}
	d := newDesk(t, e, people{})
	d.answer(slackChannel, channels.Press{
		Kind: channels.PressSubmit, User: saraUser, Approval: firstApproval, Revision: 1,
		Change: map[string]string{amountField: "120", noteField: "fine"},
	})
	d.service.Wait()
	if len(e.answers) != 1 || e.answers[0].Answer.Change[amountField] != 120.0 ||
		e.answers[0].Answer.Change[noteField] != "fine" {
		t.Errorf("got %+v, want the amount as a number and the note as text", e.answers)
	}
	empty := d.answer(slackChannel, channels.Press{
		Kind: channels.PressSubmit, User: saraUser,
		Approval: unknownApproval, Revision: 1,
	})
	if !strings.Contains(empty.Body.String(), `"value":"The time to answer ran out`) {
		t.Errorf("got %s, want a clear message on a submit with nothing to answer", empty.Body)
	}
}

func TestAC22ARefusedAnswerAndAModalOnAnUnknownApproval(t *testing.T) {
	e := &deskEngine{}
	d := newDesk(t, e, people{})
	d.answer(slackChannel, channels.Press{
		Kind: channels.PressRefuse, User: saraUser, Approval: firstApproval,
		Revision: 1,
	})
	d.answer(slackChannel, channels.Press{
		Kind: channels.PressChange, User: saraUser, Approval: unknownApproval,
		Revision: 1, Ref: "C1:1",
	})
	d.service.Wait()
	if len(e.answers) != 1 || e.answers[0].Answer.Decision != store.ApprovalDeclined {
		t.Errorf("got %+v, want one refusal of the approval", e.answers)
	}
}

func fixtureDesk(fakeSecret string, env func(string) string) *channels.Desk {
	signings := map[string]channels.Signing{slackChannel: {Scheme: slackChannel, Secret: signingEnv}, "mail": {}}
	return channels.New(channels.Options{
		Store: memory.New(), Drivers: map[string]channels.Driver{slackChannel: slack.NewFake()}, Clock: &stillClock{},
		Signings: signings, Env: env, FakeSecret: fakeSecret,
	}).Desk(&deskEngine{}, people{})
}

func TestAC36AFixtureIsSignedOnFakesOnly(t *testing.T) {
	onFakes := fixtureDesk("fake-secret", nil)
	if _, secret, ok := onFakes.Verification(slackChannel); !ok || secret != "fake-secret" {
		t.Errorf("got %q, want the fake secret", secret)
	}
	if _, _, ok := onFakes.Verification("mail"); ok {
		t.Error("got a verification for a connection with no channel")
	}
	if header, body, ok := onFakes.Fixture(slackChannel, approve(saraUser)); !ok ||
		header.Get("X-Slack-Signature") == "" || len(body) == 0 {
		t.Error("got no signed fixture on fakes")
	}
}

func TestAC36ALiveDeskReadsTheEnvSecretAndPlaysNoFixture(t *testing.T) {
	live := fixtureDesk("", func(string) string { return "live-secret" })
	if _, secret, _ := live.Verification(slackChannel); secret != "live-secret" {
		t.Errorf("got %q, want the env secret", secret)
	}
	if _, _, ok := live.Fixture(slackChannel, approve(saraUser)); ok {
		t.Error("got a fixture with no fake secret")
	}
	if _, secret, ok := fixtureDesk("", nil).Verification(slackChannel); !ok || secret != "" {
		t.Errorf("got %q, want no secret with no env", secret)
	}
}

func recorder() *httptest.ResponseRecorder {
	return httptest.NewRecorder()
}
