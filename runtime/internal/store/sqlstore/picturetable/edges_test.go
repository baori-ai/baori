package picturetable_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

const keyPlan = "plan"

func planKey() brain.Key {
	return brain.Key{Tool: toolStripe, Name: keyPlan, Value: "pro"}
}

// @obligation AC-102
// TestForgedCursorsAreRefused reads what a take does with a cursor it never gave.
func TestForgedCursorsAreRefused(t *testing.T) {
	table, _ := tableOver(t, braintest.Settings())
	forged := []string{
		"!!", base64.RawURLEncoding.EncodeToString([]byte("one-part")),
		base64.RawURLEncoding.EncodeToString([]byte("x\x00t\x00s")),
	}
	for _, cursor := range forged {
		if _, _, err := table.Take(context.Background(), tenant, cursor, 1); err == nil {
			t.Errorf("the cursor %q was read", cursor)
		}
	}
}

// @obligation AC-102
// TestAnUnreadableBodyIsParked reads a waiting row whose body is not a happening: it is parked with its reason and
// the page carries on, and a parking that fails is reported.
func TestAnUnreadableBodyIsParked(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := picturetable.New(dialect(db), braintest.Settings(), nil, counting())
	if _, err := db.ExecContext(ctx, `INSERT INTO brain_waiting (tenant, tool, source_id, body, queued, attempts, parked)
		VALUES ('acme', 'stripe', 'evt_bad', 'not json', 5, 0, 0)`); err != nil {
		t.Fatal(err)
	}
	page, next, err := table.Take(ctx, tenant, "", 5)
	if err != nil || len(page) != 0 || next != "" {
		t.Fatalf("an unreadable body gave %v %q %v", page, next, err)
	}
	var cause string
	if err = db.QueryRowContext(ctx, `SELECT error FROM brain_waiting WHERE parked = 1`).Scan(&cause); err != nil ||
		!strings.Contains(cause, "does not read") {
		t.Fatalf("the unreadable body was parked with %q %v", cause, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE brain_waiting SET parked = 0`); err != nil {
		t.Fatal(err)
	}
	failing := picturetable.New(broken(db, "DO UPDATE SET parked"), braintest.Settings(), nil, counting())
	if _, _, err = failing.Take(ctx, tenant, "", 5); err == nil {
		t.Error("a park that failed was not reported")
	}
}

// @obligation AC-90
// TestOnlyTheMatchKeysFindAThing uses a kind that declares match keys: a key outside them does not find a thing.
func TestOnlyTheMatchKeysFindAThing(t *testing.T) {
	settings := braintest.Settings()
	signup := settings.Kinds["signup"]
	signup.Match = []string{"customer"}
	settings.Kinds["signup"] = signup
	table, _ := tableOver(t, settings)
	first := filedOK(t, table, happening("evt_1", customer("cus_1"), planKey()))
	second := filedOK(t, table, happening("evt_2", customer("cus_2"), planKey()))
	same := filedOK(t, table, happening("evt_3", customer("cus_1")))
	if first.Things[0] == second.Things[0] || same.Things[0] != first.Things[0] {
		t.Fatalf("match keys found %v %v %v", first.Things, second.Things, same.Things)
	}
}

// @obligation AC-102
// TestALongCauseIsCut keeps at most 500 characters of the reason a happening was parked.
func TestALongCauseIsCut(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := picturetable.New(dialect(db), braintest.Settings(), nil, counting())
	if err := table.Park(ctx, tenant, happening("evt_9"), errors.New(strings.Repeat("x", 800))); err != nil {
		t.Fatal(err)
	}
	var kept string
	if err := db.QueryRowContext(ctx, `SELECT length(error) FROM brain_waiting`).Scan(&kept); err != nil || kept != "500" {
		t.Fatalf("the long cause was kept at %q %v", kept, err)
	}
}

// @obligation AC-93
// TestAnOldHappeningLeavesStateAlone lists by group, kind and state, and checks an older happening adds keys
// without changing state or holder, and a later one clears the holder.
func TestAnOldHappeningLeavesStateAlone(t *testing.T) {
	ctx := context.Background()
	table, _ := tableOver(t, braintest.Settings())
	filedOK(t, table, happening("evt_1", customer("cus_1")))
	old := happening("evt_0", customer("cus_1"), planKey())
	old.At = old.At.Add(-time.Hour)
	old.Touches[0].State, old.Touches[0].Holder = "active", &brain.Holder{Kind: brain.HolderNobody}
	filedOK(t, table, old)
	query := brain.Query{Group: brain.GroupCustomers, Kind: "signup", State: stateNew, Limit: 5}
	things, next, err := table.Things(ctx, tenant, query)
	if err != nil || next != "" || len(things) != 1 || things[0].State != stateNew || len(things[0].Keys) != 2 ||
		things[0].Holder.Kind != brain.HolderAgent {
		t.Fatalf("the old happening changed the thing: %+v %q %v", things, next, err)
	}
	cleared := happening("evt_5", customer("cus_1"))
	cleared.At = cleared.At.Add(time.Hour)
	cleared.Touches[0].Holder = &brain.Holder{Kind: brain.HolderNobody, Name: "ignored"}
	filedOK(t, table, cleared)
	again, _, _ := table.Things(ctx, tenant, brain.Query{})
	if again[0].Holder.Kind != brain.HolderNobody || again[0].Holder.Name != "" {
		t.Fatalf("the holder was not cleared: %+v", again[0].Holder)
	}
}

// @obligation AC-94
// TestAFlagIsRaisedOncePerSince flags a stuck thing twice for one since and once for a new since, files a happening
// with no time and no source kind, and looks up a thing that is not there.
func TestAFlagIsRaisedOncePerSince(t *testing.T) {
	ctx := context.Background()
	table, clock := tableOver(t, braintest.Settings())
	since := clock.Add(-8 * 24 * time.Hour)
	first, err := table.FlagStuck(ctx, tenant, "id-1", since, *clock)
	again, _ := table.FlagStuck(ctx, tenant, "id-1", since, *clock)
	later, _ := table.FlagStuck(ctx, tenant, "id-1", since.Add(time.Hour), *clock)
	if err != nil || !first || again || !later {
		t.Fatalf("flagged %v, again %v, after a new since %v: %v", first, again, later, err)
	}
	bare := brain.Happening{Tool: toolStripe, SourceID: "bare", What: "pinged"}
	if _, err = table.File(ctx, tenant, bare); err != nil {
		t.Fatal(err)
	}
	if _, found, err := table.Thing(ctx, tenant, "none"); found || err != nil {
		t.Errorf("a missing thing gave %v %v", found, err)
	}
}
