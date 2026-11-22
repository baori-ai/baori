package phasehwire_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/board"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func signup(source, address string) brain.Happening {
	return brain.Happening{
		Tool: stripe, SourceID: source, At: noonOf(), What: "signup", FromKind: brain.FromTool, FromName: stripe,
		Touches: []brain.Touch{{Kind: customer, State: "new", Keys: []brain.Key{
			{Tool: stripe, Name: email, Value: address},
		}, Holder: &brain.Holder{Kind: brain.HolderPerson, Name: "sales"}}},
	}
}

func outcomeOf(c called) string {
	if len(c.told) != 1 {
		return ""
	}
	outcome, _ := c.told[0]["outcome"].(string)
	return outcome
}

// @obligation AC-99
// TestPictureToolsOnceWired calls picture.file as intake and picture.stuck as watch through the ordinary tool path,
// each leaving its connector.called value, and watch calling picture.file is refused.
func TestPictureToolsOnceWired(t *testing.T) {
	g := wiredGuard(t)
	toolOf(t, g.w.Tools, "picture.file")
	filed := g.call("intake", "picture.file", "write", picture.HappeningWire(signup("evt_1", "ana@example.com")))
	if filed.err != nil || outcomeOf(filed) != executed {
		t.Fatalf("intake filing gave %v, told %v", filed.err, filed.told)
	}
	g.now = noonOf().AddDate(0, 0, 8)
	stuck := g.call("watch", "picture.stuck", accessRead, map[string]any{})
	if stuck.err != nil || outcomeOf(stuck) != executed || !strings.Contains(string(jsonOf(t, stuck.output)), customer) {
		t.Fatalf("watch stuck gave %v %s, told %v", stuck.err, jsonOf(t, stuck.output), stuck.told)
	}
	refused := g.call("watch", "picture.file", "write", picture.HappeningWire(signup("evt_2", "bo@example.com")))
	if refused.err == nil || !errors.Is(refused.err, builtin.ErrNotOffered) && !strings.Contains(refused.err.Error(),
		"not offered") {
		t.Fatalf("watch filing gave %v", refused.err)
	}
}

// paid is a happening from a second tool that touches the same customer by the email Stripe knows.
func paid(source, address string) brain.Happening {
	return brain.Happening{
		Tool: hubspot, SourceID: source, At: noonOf(), What: "deal-won", FromKind: brain.FromTool, FromName: hubspot,
		Touches: []brain.Touch{{Kind: customer, State: "active", Keys: []brain.Key{
			{Tool: stripe, Name: email, Value: address},
		}}},
	}
}

// seen reads the See board the guard mounts.
func (g *guard) seen(t *testing.T) board.Board {
	t.Helper()
	answered := g.serve(http.MethodGet, "/api/brain/board", "", phasehwire.Mounting{Version: "test"})
	var shown board.Board
	if answered.Code != http.StatusOK || json.Unmarshal(answered.Body.Bytes(), &shown) != nil {
		t.Fatalf("the board answered %d: %s", answered.Code, answered.Body)
	}
	return shown
}

func things(b board.Board) int {
	n := 0
	for _, group := range b.Groups {
		n += group.Count
	}
	return n
}

// intake runs one intake tick as the intake agent: picture.take, then picture.file for each happening taken.
func (g *guard) intake(t *testing.T) {
	t.Helper()
	taken := g.call("intake", "picture.take", accessRead, map[string]any{"limit": brain.IntakePage})
	var page struct {
		Happenings []json.RawMessage `json:"happenings"`
	}
	if taken.err != nil || json.Unmarshal(jsonOf(t, taken.output), &page) != nil || len(page.Happenings) == 0 {
		t.Fatalf("picture.take gave %v (%v)", taken.output, taken.err)
	}
	for _, happening := range page.Happenings {
		if filed := g.call("intake", "picture.file", "write", happening); filed.err != nil {
			t.Fatalf("picture.file gave %v", filed.err)
		}
	}
}

// @obligation AC-108
// TestTheBrainSeesOnceWired queues happenings from two tools through the picture the inputs route writes, finds them
// queued on the See board the guard mounts until intake files them through the ordinary tool path, then one thing
// for the customer both touch, the unhandled count, and a week later a stuck flag; the brief agent's reads of the
// week are kept as its run's result in the run database.
func TestTheBrainSeesOnceWired(t *testing.T) {
	g := wiredGuard(t)
	queued, err := g.w.Picture().Queue(context.Background(), tenant, []brain.Happening{
		signup("evt_1", ana), paid("deal_1", ana),
	})
	if err != nil || queued != 2 {
		t.Fatalf("queued %d (%v)", queued, err)
	}
	if before := g.seen(t); before.Queued != 2 || things(before) != 0 {
		t.Fatalf("before intake the board shows %+v", before)
	}
	g.intake(t)
	after := g.seen(t)
	if after.Queued != 0 || things(after) != 1 || len(after.Unhandled) == 0 {
		t.Fatalf("after intake the board shows %+v", after)
	}
	g.now = noonOf().AddDate(0, 0, 8)
	if stuck := g.call("watch", "picture.stuck", accessRead, map[string]any{}); stuck.err != nil {
		t.Fatalf("picture.stuck gave %v", stuck.err)
	}
	if week := g.seen(t); week.StuckAll != 1 {
		t.Fatalf("a week later the board shows %+v", week)
	}
	g.keepBrief(t)
}

// keepBrief runs the brief agent's reads and keeps them as its run's result, as the engine keeps WriteBrief's output.
func (g *guard) keepBrief(t *testing.T) {
	t.Helper()
	reads := map[string]any{}
	for _, name := range []string{"picture.measures", "picture.stuck", "picture.unhandled"} {
		read := g.call("brief", name, "read", map[string]any{})
		if read.err != nil {
			t.Fatalf("%s gave %v", name, read.err)
		}
		reads[name] = read.output
	}
	run := store.Run{
		ID: "run_brief", Agent: "brief", Tenant: tenant, Status: "succeeded", Created: g.now,
		Result: reads,
	}
	if err := g.store.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	kept, _, err := g.store.LoadRun("run_brief")
	if err != nil || kept.Result == nil {
		t.Fatalf("the weekly brief was not kept: %+v (%v)", kept, err)
	}
}
