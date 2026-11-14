package answering_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/store"
)

var errRaise = errors.New("raise")

const (
	slack   = "slack"
	approve = "approve"
	sara    = "sara"
)

func TestEachRefusedAnswerIsNamedByItsReason(t *testing.T) {
	for err, want := range map[error]string{
		answering.ErrHighRisk:         answering.HighRisk,
		approvers.ErrIneligible:       answering.Ineligible,
		approvers.ErrStarter:          answering.Starter,
		store.ErrApprovalExpired:      answering.Late,
		store.ErrStaleRevision:        answering.Replaced,
		store.ErrNotChangeable:        answering.Change,
		store.ErrRaised:               answering.Change,
		store.ErrNoSuchSlot:           answering.Ineligible,
		fmt.Errorf("x: %w", errRaise): answering.Change,
		errors.New("other"):           answering.Answered,
	} {
		if got := answering.ReasonOf(err, answering.Known{Err: errRaise, Reason: answering.Change}); got != want {
			t.Errorf("%v: got %q, want %q", err, got, want)
		}
	}
}

func TestAnAnswerNamingNoChannelCameFromTheConsole(t *testing.T) {
	if got := answering.Via(store.Answer{}); got != answering.ViaConsole {
		t.Errorf("got %q", got)
	}
	if got := answering.Via(store.Answer{Via: slack}); got != slack {
		t.Errorf("got %q", got)
	}
}

func TestTheAnsweredValueCarriesTheLastAnswer(t *testing.T) {
	approval := store.Approval{ID: "a1", Count: 2, Answers: []store.Answer{
		{Decision: approve, By: "x"},
		{Decision: approve, By: sara, Via: slack, Comment: "ok", Change: map[string]any{"amount": 1}},
	}}
	want := map[string]any{
		"approvalId": "a1", "decision": approve, "by": sara, "received": 2, "needed": 2,
		"via": slack, "comment": "ok", "change": map[string]any{"amount": 1},
	}
	if got := answering.Value(approval); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	plain := answering.Value(store.Approval{ID: "a2", Answers: []store.Answer{{Decision: "deny", By: "x"}}})
	if _, has := plain["via"]; has || len(plain) != 5 {
		t.Errorf("got %v", plain)
	}
}

func TestARefusalNamesItsIdentityOnlyWhenItMaps(t *testing.T) {
	refusal := answering.Refusal{Via: slack, Reason: answering.Unmapped, User: "U1"}
	if got := refusal.Value("a1", "s"); len(got) != 5 || got["channelUser"] != "U1" {
		t.Errorf("got %v", got)
	}
	refusal.Identity = sara
	if got := refusal.Value("a1", "s"); got["identity"] != sara {
		t.Errorf("got %v", got)
	}
}

type directory struct {
	found approvers.Identity
	ok    bool
	err   error
}

func (d directory) Person(string) (approvers.Identity, bool, error) {
	return d.found, d.ok, d.err
}

func TestATypedNameIsLookedUpWhenThereIsADirectory(t *testing.T) {
	person := approvers.Identity{Name: sara, Roles: []string{"finance"}}
	if who, err := answering.Who(nil, sara); err != nil || who.Name != sara || len(who.Roles) != 0 {
		t.Errorf("no directory: %v %v", who, err)
	}
	if who, err := answering.Who(directory{found: person, ok: true}, sara); err != nil || len(who.Roles) != 1 {
		t.Errorf("found: %v %v", who, err)
	}
	if who, err := answering.Who(directory{}, "bo"); err != nil || who.Name != "bo" {
		t.Errorf("unknown: %v %v", who, err)
	}
	broken := errors.New("unreadable")
	if _, err := answering.Who(directory{err: broken}, "bo"); !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
}

func TestAnApprovalIsDueOnlyOnceItsDeadlineHasCome(t *testing.T) {
	now := time.Unix(1000, 0)
	deadlines := map[time.Time]bool{{}: false, now: true, now.Add(-time.Second): true, now.Add(time.Second): false}
	for expires, want := range deadlines {
		if got := answering.Due(store.Approval{ExpiresAt: expires}, now); got != want {
			t.Errorf("%v: got %v", expires, got)
		}
	}
}
