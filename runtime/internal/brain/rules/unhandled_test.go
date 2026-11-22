package rules_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/rules"
)

func nobody() brain.Holder {
	return brain.Holder{Kind: brain.HolderNobody}
}

// @obligation AC-95
// TestAHappeningWithNoAgentIsCountedOnce files one source event with no handler twice and finds it counted once for
// its kind, and said once.
func TestAHappeningWithNoAgentIsCountedOnce(t *testing.T) {
	ctx := context.Background()
	table, _ := tableOver(t)
	said := []event{}
	rule := rules.Unhandled{Picture: table, Emit: recorder(&said)}
	for _, h := range []brain.Happening{
		held("evt_1", noon(), nobody(), "", customer("cus_1")),
		held("evt_1", noon(), nobody(), "", customer("cus_1")),
		held("evt_2", noon(), nobody(), "intake", customer("cus_2")),
	} {
		if _, err := rule.File(ctx, tenant, h); err != nil {
			t.Fatal(err)
		}
	}
	countedOnce(t, rule, said)
}

func countedOnce(t *testing.T, rule rules.Unhandled, said []event) {
	t.Helper()
	counted, err := rule.Unhandled(context.Background(), tenant)
	total, _ := rule.Count(context.Background(), tenant)
	if err != nil || len(counted) != 1 || counted[0].Count != 1 || counted[0].Kind != kindSignup || total != 1 {
		t.Fatalf("counted %+v %v, total %d", counted, err, total)
	}
	if len(said) != 1 || said[0].name != "happening.unhandled" || said[0].value["kind"] != kindSignup {
		t.Fatalf("said %v", said)
	}
}

type failing struct{ brain.Picture }

func (failing) File(context.Context, string, brain.Happening) (brain.Filed, error) {
	return brain.Filed{}, errors.New("down")
}

func (failing) Unhandled(context.Context, string) ([]brain.Unhandled, error) {
	return nil, errors.New("down")
}

// @obligation AC-95
// TestTheNoAgentRuleSaysNothingForAFailedFiling covers a filing that fails and a count that fails.
func TestTheNoAgentRuleSaysNothingForAFailedFiling(t *testing.T) {
	ctx := context.Background()
	said := []event{}
	rule := rules.Unhandled{Picture: failing{}, Emit: recorder(&said)}
	if _, err := rule.File(ctx, tenant, brain.Happening{}); err == nil || len(said) != 0 {
		t.Errorf("a failed filing gave %v and said %v", err, said)
	}
	if _, err := rule.Count(ctx, tenant); err == nil {
		t.Error("a failed count was not reported")
	}
}

// @obligation AC-95
// TestAHappeningWithNoThingIsNamedNone says the kind of a happening that touches nothing is none.
func TestAHappeningWithNoThingIsNamedNone(t *testing.T) {
	table, _ := tableOver(t)
	said := []event{}
	rule := rules.Unhandled{Picture: table, Emit: recorder(&said)}
	bare := brain.Happening{Tool: toolStripe, SourceID: "b", What: "x"}
	if _, err := rule.File(context.Background(), tenant, bare); err != nil {
		t.Fatal(err)
	}
	if len(said) != 1 || said[0].value["kind"] != "none" {
		t.Errorf("said %v", said)
	}
}

// @obligation AC-95
// TestNothingCrossingToEgretCarriesBusinessContent plants a canary in a happening's keys, runs the filing and both
// rules, and finds every event free of it.
func TestNothingCrossingToEgretCarriesBusinessContent(t *testing.T) {
	ctx := context.Background()
	table, c := tableOver(t)
	said := []event{}
	canary := "CANARY-ada-lovelace-secret-plan"
	orphan := held("evt_1", noon(), agentHolder(), "", brain.Key{Tool: toolStripe, Name: "customer", Value: canary})
	if _, err := (rules.Unhandled{Picture: table, Emit: recorder(&said)}).File(ctx, tenant, orphan); err != nil {
		t.Fatal(err)
	}
	c.Set(noon().Add(9 * 24 * time.Hour))
	stuck := rules.Stuck{Picture: table, Flags: table, Now: c.Now, Emit: recorder(&said)}
	if _, err := stuck.Scan(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	if len(said) != 2 {
		t.Fatalf("said %v", said)
	}
	for _, each := range said {
		for field, value := range each.value {
			if text, isText := value.(string); isText && strings.Contains(text, canary) {
				t.Errorf("the %s event carries the canary in %s", each.name, field)
			}
		}
	}
}
