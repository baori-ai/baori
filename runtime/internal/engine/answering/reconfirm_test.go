package answering_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestTD01M77BT3GQAc29TheWindowHoldsAtItsLimitAndRefusesOneSecondPast(t *testing.T) {
	signedIn := time.Unix(1793714400, 0)
	person := &callers.Person{Issuer: "shop", Subject: "00u1sara", AuthTime: signedIn}
	cases := []struct {
		name   string
		person *callers.Person
		window time.Duration
		since  time.Duration
		want   bool
	}{
		{"one second before the default", person, 0, 5*time.Minute - time.Second, true},
		{"at the default", person, 0, 5 * time.Minute, true},
		{"one second past the default", person, 0, 5*time.Minute + time.Second, false},
		{"at an issuer's own window", person, 2 * time.Minute, 2 * time.Minute, true},
		{"one second past an issuer's own window", person, 2 * time.Minute, 2*time.Minute + time.Second, false},
		{"a sign-in later than now", person, 0, -time.Second, false},
		{"no sign-in", nil, 0, 0, false},
		{"no auth time", &callers.Person{Issuer: "shop"}, 0, 0, false},
	}
	for _, c := range cases {
		if got := answering.Fresh(c.person, c.window, signedIn.Add(c.since)); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAC29EachWayOfAnsweringAHighRiskApprovalMeetsItsCheck(t *testing.T) {
	now := time.Unix(1793714400, 0)
	fresh := &callers.Person{AuthTime: now}
	channel, key, signIn := answering.ByChannel, answering.ByKey, answering.BySignIn
	for name, c := range map[string]struct {
		risky answering.Risky
		want  error
	}{
		"a chat channel":                   {answering.Risky{Through: channel, Live: true}, answering.ErrHighRisk},
		"an operator key on fakes":         {answering.Risky{Through: key}, nil},
		"an operator key live":             {answering.Risky{Through: key, Live: true}, answering.ErrReconfirm},
		"a fresh sign-in":                  {answering.Risky{Through: signIn, SignedIn: fresh}, nil},
		"a negative window is the default": {answering.Risky{Through: signIn, SignedIn: fresh, Window: -1}, nil},
		"a console answer, no sign-in":     {answering.Risky{Through: signIn, Live: true}, answering.ErrReconfirm},
	} {
		if got := c.risky.Check(now); !errors.Is(got, c.want) {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
	if got := answering.ReasonOf(answering.ErrReconfirm); got != answering.Reconfirm {
		t.Errorf("got %q, want the reconfirm reason", got)
	}
}

func TestAC35TheAnsweredValueCarriesThePersonAndTheSignInTimeOnlyUnderASignIn(t *testing.T) {
	at := time.Unix(1793714400, 0)
	signed := store.Approval{ID: "apr_1", Answers: []store.Answer{{
		By: "sara", Decision: store.ApprovalApproved, Via: "console", Person: "shop#00u1sara", SignedInAt: at,
		At: at.Add(time.Minute),
	}}}
	value := answering.Value(signed)
	if value["person"] != "shop#00u1sara" || value["signedInAt"] != at.UnixMilli() || value["via"] != "console" ||
		value["answeredAt"] != at.Add(time.Minute).UnixMilli() {
		t.Errorf("got %v, want the person, the sign-in time and the channel", value)
	}
	signed.Answers[0].Person = ""
	if _, found := answering.Value(signed)["signedInAt"]; found {
		t.Error("an answer with no sign-in carries a sign-in time")
	}
}
