package picture_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// @obligation AC-90
// TestTwoToolsFileOneThing files a signup from Stripe and the same email from HubSpot, and finds one thing with both
// tools' keys.
func TestTwoToolsFileOneThing(t *testing.T) {
	w := newWorld(t)
	email := func(tool string) brain.Key { return key(tool, keyMail, "ada@example.com") }
	first := filed(t, w, signup(stripe, "evt_1", noon(), email(stripe), key(stripe, keyCustomer, "cus_1")))
	second := filed(t, w, signup(hubspot, "hs_1", noon(), email(hubspot), key(hubspot, "contact", "c_9")))
	if first.Created != 1 || second.Created != 0 || second.Things[0] != first.Things[0] {
		t.Fatalf("the second tool made another thing: %+v %+v", first, second)
	}
	thing, found, err := w.picture.Thing(context.Background(), tenant, first.Things[0])
	must(t, err)
	tools := map[string]bool{}
	for _, k := range thing.Keys {
		tools[k.Tool] = true
	}
	if !found || len(thing.Keys) != 3 || !tools[stripe] || !tools[hubspot] {
		t.Fatalf("the one thing holds %+v", thing)
	}
	all, _, err := w.picture.Things(context.Background(), tenant, brain.Query{})
	must(t, err)
	if len(all) != 1 {
		t.Fatalf("the picture holds %d things, want 1", len(all))
	}
}

// @obligation AC-91
// TestTwoMatchingThingsAreLinkedAndFlaggedNeverJoined files a happening whose keys find two things: both stay, linked
// same-as both ways, and a join flag is raised for a person.
func TestTwoMatchingThingsAreLinkedAndFlaggedNeverJoined(t *testing.T) {
	w := newWorld(t)
	a := filed(t, w, signup(stripe, "evt_1", noon(), key(stripe, keyCustomer, "cus_1")))
	b := filed(t, w, signup(hubspot, "hs_1", noon(), key(hubspot, "contact", "c_9")))
	both := func(source string) brain.Filed {
		return filed(t, w, signup("crm", source, noon(), key(stripe, keyCustomer, "cus_1"), key(hubspot, "contact", "c_9")))
	}
	if first := both("crm_1"); first.Linked != 1 || first.Created != 0 || len(first.JoinFlags) != 1 {
		t.Fatalf("filing over two things gave %+v", first)
	}
	linkedBothWays(t, w, a.Things[0], b.Things[0])
	if again := both("crm_2"); again.Linked != 0 || len(again.JoinFlags) != 0 {
		t.Fatalf("a link already made was made and flagged again: %+v", again)
	}
}

func linkedBothWays(t *testing.T, w *world, a, b string) {
	t.Helper()
	ctx := context.Background()
	first, _, _ := w.picture.Thing(ctx, tenant, a)
	second, _, _ := w.picture.Thing(ctx, tenant, b)
	if len(first.Links) != 1 || first.Links[0] != second.ID || len(second.Links) != 1 || second.Links[0] != first.ID {
		t.Fatalf("the two things are not linked both ways: %+v %+v", first, second)
	}
	m, err := w.picture.Measures(ctx, tenant, noon())
	must(t, err)
	if m.ByGroup[brain.GroupCustomers] != 2 || m.JoinFlags != 2 {
		t.Fatalf("the two things were joined or not flagged: %+v", m)
	}
}

// @obligation AC-92
// TestAHappeningIsFiledOnce delivers one source event in two batches, the second late, and files it once.
func TestAHappeningIsFiledOnce(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	h := signup(stripe, "evt_1", noon(), key(stripe, keyCustomer, "cus_1"))
	queued, err := w.picture.Queue(ctx, tenant, []brain.Happening{h})
	must(t, err)
	must(t, countQueued(w, int64(queued)))
	first, err := w.intake().Tick(ctx, tenant)
	must(t, err)
	w.clock.Set(noon().Add(48 * time.Hour))
	late, err := w.picture.Queue(ctx, tenant, []brain.Happening{h})
	must(t, err)
	again, err := w.picture.File(ctx, tenant, h)
	must(t, err)
	things, _, err := w.picture.Things(ctx, tenant, brain.Query{})
	must(t, err)
	count := rows(t, w, `SELECT COUNT(*) FROM brain_happenings`)
	if first.Filed != 1 || late != 0 || !again.Duplicate || len(things) != 1 || count[0] != "1" {
		t.Fatalf("filed %d, queued late %d, duplicate %v, %d things, %s happenings", first.Filed, late, again.Duplicate,
			len(things), count[0])
	}
}
