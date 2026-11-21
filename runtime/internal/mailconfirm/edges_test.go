package mailconfirm_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestALinkOfAnotherKeyOrApprovalIsNotALink(t *testing.T) {
	r := newRig(t, nil)
	for _, path := range []string{
		mailconfirm.Prefix + "not-base64!", mailconfirm.Prefix + "c2hvcnQ",
		mailconfirm.Prefix + strings.Repeat("A", 60), r.link(func(l *mailconfirm.Link) { l.Approval = "apr-9" }),
	} {
		expectText(t, r.get(path), http.StatusNotFound, mailconfirm.NotALink)
	}
	if _, err := mailconfirm.NewLinks([]byte("short")); !errors.Is(err, mailconfirm.ErrKey) {
		t.Fatalf("a short key gave %v", err)
	}
	empty, _ := r.links.Seal(mailconfirm.Link{})
	if _, err := r.links.Open(empty); !errors.Is(err, mailconfirm.ErrLink) {
		t.Fatalf("a link with no approval opened: %v", err)
	}
}

func TestTheStylesheetsAreServed(t *testing.T) {
	r := newRig(t, func(o *mailconfirm.Options) {
		o.Tokens = fstest.MapFS{"tokens.css": {Data: []byte(":root{--color-text:#000}")}}
	})
	expectText(t, r.get(mailconfirm.TokensPath), http.StatusOK, "--color-text")
	expectText(t, r.get(mailconfirm.StylePath), http.StatusOK, "var(--color-background")
	none := newRig(t, nil)
	expectText(t, none.get(mailconfirm.TokensPath), http.StatusNotFound, "")
	missing := newRig(t, func(o *mailconfirm.Options) { o.Tokens = fstest.MapFS{} })
	expectText(t, missing.get(mailconfirm.TokensPath), http.StatusNotFound, "")
}

func TestAPostWithoutAButtonShowsTheChoiceAgain(t *testing.T) {
	r := newRig(t, nil)
	path := r.link(nil)
	expectText(t, r.press(path, "maybe"), http.StatusOK, mailconfirm.ConfirmText("Refund order 1042"))
	expectText(t, r.do(http.MethodPost, path, nil, nil), http.StatusOK, "Approve or reject")
	noChallenge := url.Values{fieldDecision: {mailconfirm.ValueApprove}}
	expectText(t, r.do(http.MethodPost, path+"/redeem", noChallenge, nil), http.StatusOK, "Approve or reject")
	expectText(t, r.do(http.MethodPost, r.link(func(l *mailconfirm.Link) { l.Approval = "apr-9" })+"/redeem", nil, nil),
		http.StatusNotFound, mailconfirm.NotALink)
	r.expectCount(0)
}

func TestARefusedAnswerSaysWhy(t *testing.T) {
	for err, want := range map[error]string{
		store.ErrApprovalExpired: mailconfirm.ExpiredText,
		approvers.ErrIneligible:  mailconfirm.WrongText,
		approvers.ErrStarter:     mailconfirm.WrongText,
		errors.New("the store"):  mailconfirm.UsedText,
	} {
		r := newRig(t, nil)
		r.desk.refuse = err
		got := r.press(r.link(nil), mailconfirm.ValueApprove)
		if !strings.Contains(got.body, want) {
			t.Errorf("%v gave %s, want %s", err, got.body, want)
		}
	}
}

type brokenSpent struct{}

func (brokenSpent) Spend(context.Context, string, time.Time) (bool, error) {
	return false, errors.New("down")
}
func (brokenSpent) Used(context.Context, string) (bool, error) { return false, nil }

func TestASpentStoreThatFailsRecordsNothing(t *testing.T) {
	r := newRig(t, func(o *mailconfirm.Options) { o.Spent = brokenSpent{} })
	expectText(t, r.press(r.link(nil), mailconfirm.ValueApprove), http.StatusGone, mailconfirm.UsedText)
	r.expectCount(0)
}

type failingGate struct{ redeem error }

func (failingGate) Challenge(context.Context, string, stepup.Action) (stepup.Challenge, error) {
	return stepup.Challenge{}, errors.New("no store")
}

func (g failingGate) Redeem(context.Context, string, string, stepup.Action) error { return g.redeem }

func TestAHighRiskLinkWithoutAGateNeverAnswers(t *testing.T) {
	for _, gate := range []mailconfirm.Challenger{nil, failingGate{redeem: stepup.ErrExpired}} {
		r := newRig(t, func(o *mailconfirm.Options) { o.Gate = gate })
		path := r.high()
		got := r.press(path, mailconfirm.ValueReject)
		expectText(t, got, http.StatusOK, "Reject: Refund order 1042")
		if strings.Contains(got.body, "/console/step-up") {
			t.Fatalf("a failed challenge still links to the prompt: %s", got.body)
		}
		redeemed := r.redeem(path, mailconfirm.ValueReject, "x")
		if !strings.Contains(redeemed.body, mailconfirm.PasskeyText) && !strings.Contains(redeemed.body, "Approve or") {
			t.Fatalf("the redeem gave %s", redeemed.body)
		}
		r.expectCount(0)
	}
	used := newRig(t, func(o *mailconfirm.Options) { o.Gate = failingGate{redeem: stepup.ErrUsed} })
	path := used.link(func(l *mailconfirm.Link) { l.High = true })
	got := used.redeem(path, mailconfirm.ValueApprove, "x")
	expectText(t, got, http.StatusGone, mailconfirm.UsedText)
	used.expectCount(0)
}

func TestASignedInPersonWithoutAnIssuerIsKept(t *testing.T) {
	r := newRig(t, nil)
	path := r.link(func(l *mailconfirm.Link) { l.High, l.Person = true, "" })
	full := r.press(path, mailconfirm.ValueApprove)
	challenge := between(full.body, `name="challenge" value="`, `"`)
	if err := r.gate.Hold(context.Background(), challenge, "held"); err != nil {
		t.Fatal(err)
	}
	r.redeem(path, mailconfirm.ValueApprove, challenge)
	r.expectCount(1)
	if got := r.desk.recorded[0].SignedIn; got.Issuer != "" || got.Subject != annName {
		t.Fatalf("the person is %+v", got)
	}
}

func TestTheSameSignedInPersonMayOpenTheLink(t *testing.T) {
	r := newRig(t, func(o *mailconfirm.Options) {
		o.Session = func(*http.Request) (string, bool) { return annPerson, true }
	})
	expectText(t, r.get(r.link(nil)), http.StatusOK, "Approve or reject")
}

func TestIsFormNamesTheConfirmPosts(t *testing.T) {
	for path, want := range map[string]bool{"/approve/abc": true, "/approve/": false, "/api/approvals/x": false} {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, nil)
		if mailconfirm.IsForm(request) != want {
			t.Errorf("IsForm(%s) is %v", path, !want)
		}
	}
	get := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/approve/abc", nil)
	if mailconfirm.IsForm(get) {
		t.Error("a GET is a form post")
	}
}

func TestMemorySpentForgetsExpiredLinks(t *testing.T) {
	c := &clock{now: begin()}
	spent := mailconfirm.NewMemorySpent(c)
	ctx := context.Background()
	if first, _ := spent.Spend(ctx, "a", begin().Add(time.Minute)); !first {
		t.Fatal("the first spend was refused")
	}
	if first, _ := spent.Spend(ctx, "a", begin().Add(time.Minute)); first {
		t.Fatal("the second spend went through")
	}
	c.move(time.Minute)
	_, _ = spent.Spend(ctx, "b", begin().Add(time.Hour))
	if used, _ := spent.Used(ctx, "a"); used {
		t.Fatal("an expired link was kept")
	}
}
