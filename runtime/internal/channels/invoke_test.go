package channels_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	ownTenant   = "11111111-2222-3333-4444-555555555555"
	lockedField = "email"
)

var errOutsideHost = errors.New("the host is outside")

type invokeDesk struct {
	desk   *channels.Desk
	engine *deskEngine
	fake   *teams.Fake
	logs   *bytes.Buffer
}

func newInvokeDesk(t *testing.T, note engine.ChannelNote) invokeDesk {
	t.Helper()
	fake, err := teams.NewFake(teams.FakeOptions{Tenant: ownTenant, Reach: func(host string) error {
		if host == "smba.trafficmanager.net" {
			return nil
		}
		return errOutsideHost
	}})
	if err != nil {
		t.Fatal(err)
	}
	st, logs, e := memory.New(), &bytes.Buffer{}, &deskEngine{}
	service, _ := serviceOf(st, fake, logs)
	if err := st.CreateApproval(note.Approval); err != nil {
		t.Fatal(err)
	}
	service.Tell(note)
	return invokeDesk{desk: service.Desk(e, people{}), engine: e, fake: fake, logs: logs}
}

func (d invokeDesk) answer(press channels.Press, tenant, address string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	d.desk.Answer(w, slackChannel, teams.Activity(press, tenant, address))
	return w
}

func press(kind, user string) channels.Press {
	return channels.Press{Kind: kind, User: user, Approval: firstApproval, Revision: 1, Trigger: "29:1"}
}

func TestAC39AWaitingChannelGetsEveryReplyInItsInvokeAndNoCallOfItsOwn(t *testing.T) {
	d := newInvokeDesk(t, refundNote())
	sent := len(d.fake.Sent())
	cases := []struct {
		press channels.Press
		said  string
	}{
		{press(channels.PressApprove, saraUser), "Your answer was recorded."},
		{press(channels.PressRefuse, "U09"), "You are not set up"},
		{press(channels.PressChange, saraUser), `"id":"note"`},
		{channels.Press{
			Kind: channels.PressSubmit, User: saraUser, Approval: firstApproval, Revision: 1,
			Change: map[string]string{lockedField: "x"},
		}, "This field cannot be changed here."},
	}
	for _, c := range cases {
		w := d.answer(c.press, ownTenant, teams.FakeService)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), c.said) {
			t.Errorf("%s: got %d %s, want %q", c.press.Kind, w.Code, w.Body.String(), c.said)
		}
	}
	if len(d.fake.Sent()) != sent || len(d.engine.answers) != 1 || len(d.engine.refusals) != 2 ||
		d.engine.refusals[1].Reason != changeRefused {
		t.Errorf("got %d calls, %d answers and %+v", len(d.fake.Sent())-sent, len(d.engine.answers), d.engine.refusals)
	}
}

func TestAC37APressFromAnotherTenantIsRefusedAsOtherTenantBeforeAnyOtherCheck(t *testing.T) {
	d := newInvokeDesk(t, refundNote())
	badSubmit := press(channels.PressSubmit, saraUser)
	badSubmit.Change = map[string]string{lockedField: "x"}
	for _, p := range []channels.Press{
		press(channels.PressApprove, saraUser), press(channels.PressChange, saraUser), badSubmit,
	} {
		w := d.answer(p, "99999999-2222-3333-4444-555555555555", teams.FakeService)
		if !strings.Contains(w.Body.String(), "another organisation's Teams") {
			t.Errorf("%s: got %s, want the reason named to the presser", p.Kind, w.Body.String())
		}
	}
	if len(d.engine.answers) != 0 || len(d.engine.refusals) != 3 {
		t.Fatalf("got %d answers and %+v, want three refusals recorded", len(d.engine.answers), d.engine.refusals)
	}
	for _, r := range d.engine.refusals {
		if r.Reason != "other-tenant" {
			t.Errorf("a refusal was recorded as %q, want other-tenant", r.Reason)
		}
	}
}

func TestAC42APressNamingAnAddressOutsideTheHostsGetsNoCallAndNoAnswer(t *testing.T) {
	d := newInvokeDesk(t, refundNote())
	sent := len(d.fake.Sent())
	w := d.answer(press(channels.PressApprove, saraUser), ownTenant, "https://evil.example/teams/")
	if w.Code != http.StatusForbidden || len(d.fake.Sent()) != sent || len(d.engine.answers) != 0 ||
		!strings.Contains(d.logs.String(), "outside its connection's hosts") {
		t.Errorf("got %d and %s, want 403, nothing sent and the refusal logged", w.Code, d.logs.String())
	}
}

func TestAC44AChangePressAfterTheDeadlineOrOnAnAnsweredApprovalOpensNoForm(t *testing.T) {
	late := refundNote()
	late.Approval.ExpiresAt = time.Unix(1793714400, 0)
	d := newInvokeDesk(t, late)
	if w := d.answer(press(channels.PressChange, saraUser), ownTenant, teams.FakeService); !strings.Contains(
		w.Body.String(), "The time to answer this approval ran out") {
		t.Errorf("got %s, want the late reply", w.Body.String())
	}
	gone := press(channels.PressChange, saraUser)
	gone.Approval = unknownApproval
	if w := d.answer(gone, ownTenant, teams.FakeService); !strings.Contains(w.Body.String(), "already has its answer") {
		t.Errorf("got %s, want the answered reply", w.Body.String())
	}
}
