package scope_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAScopeHoldsTheInputAndEachStepsOutput(t *testing.T) {
	s := scope.New(map[string]any{"id": "a"}, nil)
	s.Set("order", map[string]any{"total": 40.0}, false)
	value, found := s.Lookup("order.total")
	if !found || value != 40.0 {
		t.Fatalf("order.total is %v, %v", value, found)
	}
	if value, found := s.Lookup("input.id"); !found || value != "a" {
		t.Fatalf("input.id is %v, %v", value, found)
	}
}

func TestASnapshotIsACopy(t *testing.T) {
	s := scope.New(nil, nil)
	snapshot := s.Snapshot()
	snapshot["later"] = true
	if _, found := s.Lookup("later"); found {
		t.Fatal("a change to the snapshot reached the scope")
	}
}

func TestLookupStopsAtAMissingOrFlatSegment(t *testing.T) {
	values := map[string]any{"order": map[string]any{"id": "a"}, "flat": 1}
	for _, path := range []string{"order.total", "flat.more", "nothing"} {
		if value, found := scope.LookupIn(values, path); found {
			t.Errorf("%s found %v", path, value)
		}
	}
}

func TestReadsUntrustedFollowsTheHeadOfEachRead(t *testing.T) {
	s := scope.New(nil, nil)
	s.Set("mail", "text", true)
	s.Set("order", "text", false)
	if !s.ReadsUntrusted([]string{"order.id", "mail.body"}) {
		t.Error("a read of outside content was not seen")
	}
	if s.ReadsUntrusted([]string{"order.id"}) {
		t.Error("a trusted read was called outside content")
	}
}

func TestMemoryRulingAReadsUntrustedFollowsEachUntrustedInputPath(t *testing.T) {
	s := scope.New(map[string]any{"id": "c-42", "body": "hi"}, []string{"input.body", "input.order.note"})
	for _, read := range []string{"input.body", "input.body.length", "input", "input.order", "input.order.note"} {
		if !s.ReadsUntrusted([]string{read}) {
			t.Errorf("%s reads untrusted input but was called trusted", read)
		}
	}
	for _, read := range []string{"input.id", "input.bodyText", "input.order.id", "actor.kind"} {
		if s.ReadsUntrusted([]string{read}) {
			t.Errorf("%s reads only trusted input but was called untrusted", read)
		}
	}
}

func cost(amount float64, currency string) *events.Cost {
	return &events.Cost{TokensIn: 1, TokensOut: 2, Money: &plan.Money{Amount: amount, Currency: currency}}
}

func TestATallySumsMoneyExactly(t *testing.T) {
	var tally scope.Tally
	if !tally.Add(cost(0.0004, "EUR")) || !tally.Add(cost(0.0031, "EUR")) {
		t.Fatal("a cost in the same currency did not fit")
	}
	total := tally.Total()
	if total.Money.Amount != 0.0035 || total.Money.Currency != "EUR" || total.TokensIn != 2 || total.TokensOut != 4 {
		t.Fatalf("total is %+v, %+v", total, total.Money)
	}
}

func TestATallyRefusesASecondCurrency(t *testing.T) {
	var tally scope.Tally
	tally.Add(cost(1, "EUR"))
	if tally.Add(cost(1, "USD")) {
		t.Fatal("a second currency fitted the total")
	}
}

func TestATallyWithNothingCountedHasNoTotal(t *testing.T) {
	var tally scope.Tally
	if !tally.Add(nil) || tally.Total() != nil {
		t.Fatal("a nil cost counted")
	}
}

func TestATallyOfTokensAloneHasNoMoney(t *testing.T) {
	var tally scope.Tally
	if !tally.Add(&events.Cost{TokensIn: 3}) {
		t.Fatal("a cost with no money did not fit")
	}
	if total := tally.Total(); total == nil || total.Money != nil || total.TokensIn != 3 {
		t.Fatalf("total is %+v", total)
	}
}

func TestTheActorKeepsItsNameAndClientOnlyWhenItHasThem(t *testing.T) {
	s := scope.New(nil, nil)
	s.SetActor("system", "", "")
	if actor, _ := s.Lookup("actor"); len(actor.(map[string]any)) != 1 {
		t.Fatalf("a bare actor is %v", actor)
	}
	s.SetActor("user", "sara", "console")
	if name, _ := s.Lookup("actor.name"); name != "sara" {
		t.Fatalf("actor.name is %v", name)
	}
	if client, _ := s.Lookup("actor.client"); client != "console" {
		t.Fatalf("actor.client is %v", client)
	}
	if s.ReadsUntrusted([]string{"actor.kind"}) {
		t.Fatal("the actor the guard set is untrusted")
	}
}

func TestASetWithUntrustedFieldsTrustsOnlyTheRestOfTheRecord(t *testing.T) {
	s := scope.New(nil, nil)
	s.Set("notes", map[string]any{"topic": "a", "body": "b"}, false, "body")
	if !s.ReadsUntrusted([]string{"notes.body"}) || s.ReadsUntrusted([]string{"notes.topic"}) {
		t.Fatal("only notes.body is untrusted")
	}
	s.Set("notes", map[string]any{"topic": "a"}, false)
	if s.ReadsUntrusted([]string{"notes.body"}) {
		t.Fatal("a new set keeps the untrusted field of the one before")
	}
}
