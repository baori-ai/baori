package rules_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/rules"
)

const week = 7 * 24 * time.Hour

func scanner(t *testing.T, rule rules.Stuck, c *clock) func(time.Duration) int {
	t.Helper()
	return func(after time.Duration) int {
		c.Set(noon().Add(after))
		fresh, err := rule.Scan(context.Background(), tenant)
		must(t, err)
		return len(fresh)
	}
}

// @obligation AC-94
// TestStuckBoundaryAndFlagOnce runs the stuck rule on an injected clock at 6 days 23 hours, at exactly 7 days and at 8
// days: not flagged, flagged once, not flagged again.
func TestStuckBoundaryAndFlagOnce(t *testing.T) {
	table, c := tableOver(t)
	_, err := table.File(context.Background(), tenant, held("evt_1", noon(), agentHolder(), "intake", customer("cus_1")))
	must(t, err)
	said := []event{}
	scan := scanner(t, rules.Stuck{Picture: table, Flags: table, Now: c.Now, Emit: recorder(&said)}, c)
	if n := scan(week - time.Hour); n != 0 {
		t.Fatalf("flagged %d an hour before seven days", n)
	}
	if n := scan(week); n != 1 || len(said) != 1 || said[0].name != "thing.stuck" || said[0].value["days"] != 7 {
		t.Fatalf("flagged %d at seven days, said %v", n, said)
	}
	if n := scan(8 * 24 * time.Hour); n != 0 || len(said) != 1 {
		t.Fatalf("flagged %d again at eight days", n)
	}
}

// @obligation AC-94
// TestAThingIsFlaggedAgainOnlyAfterItsHolderChanges hands a flagged thing to a person and finds it flagged again only
// once the new holder has waited the stuck age.
func TestAThingIsFlaggedAgainOnlyAfterItsHolderChanges(t *testing.T) {
	ctx := context.Background()
	table, c := tableOver(t)
	_, err := table.File(ctx, tenant, held("evt_1", noon(), agentHolder(), "intake", customer("cus_1")))
	must(t, err)
	said := []event{}
	scan := scanner(t, rules.Stuck{Picture: table, Flags: table, Now: c.Now, Emit: recorder(&said)}, c)
	if n := scan(8 * 24 * time.Hour); n != 1 {
		t.Fatalf("flagged %d at eight days", n)
	}
	person := brain.Holder{Kind: brain.HolderPerson, Name: "finance"}
	_, err = table.File(ctx, tenant, held("evt_2", noon().Add(8*24*time.Hour), person, "intake", customer("cus_1")))
	must(t, err)
	if n := scan(8*24*time.Hour + time.Hour); n != 0 {
		t.Fatalf("flagged %d an hour after the holder changed", n)
	}
	if n := scan(16 * 24 * time.Hour); n != 1 || len(said) != 2 {
		t.Fatalf("flagged %d after the new holder waited eight days, said %v", n, said)
	}
}

type brokenFlags struct{}

func (brokenFlags) FlagStuck(context.Context, string, string, time.Time, time.Time) (bool, error) {
	return false, errors.New("down")
}

// @obligation AC-94
// TestTheStuckRuleFailsOnABrokenFlagStoreAndSaysNothingWithoutAnEmitter covers the edges of the scan.
func TestTheStuckRuleFailsOnABrokenFlagStoreAndSaysNothingWithoutAnEmitter(t *testing.T) {
	ctx := context.Background()
	table, c := tableOver(t)
	_, err := table.File(ctx, tenant, held("evt_1", noon(), agentHolder(), "intake", customer("cus_1")))
	must(t, err)
	c.Set(noon().Add(10 * 24 * time.Hour))
	if _, err = (rules.Stuck{Picture: table, Flags: brokenFlags{}, Now: c.Now}).Scan(ctx, tenant); err == nil {
		t.Error("a broken flag store was not reported")
	}
	quiet := rules.Stuck{Picture: table, Flags: table, Now: c.Now}
	if fresh, err := quiet.Scan(ctx, tenant); err != nil || len(fresh) != 1 {
		t.Errorf("a scan with no emitter gave %v %v", fresh, err)
	}
}
