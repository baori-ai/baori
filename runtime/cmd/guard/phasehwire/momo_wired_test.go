package phasehwire_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	momoswitch "github.com/baori-ai/baori/runtime/internal/learning/switch"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// @obligation AC-67
// TestMomoSignalsOnceWired calls runs.signals and lessons.propose as Momo's run would, through the ordinary tool
// path: each leaves a connector.called value on the baori connection, the scan reads the run database through
// store.Store, and a customer agent calling the same tool is refused before it runs.
func TestMomoSignalsOnceWired(t *testing.T) {
	g := wiredGuard(t)
	scanned := g.call(agentMomo, "runs.signals", accessRead, map[string]any{keyAgent: refund})
	if scanned.err != nil || outcomeOf(scanned) != executed || scanned.told[0]["connection"] != "baori" {
		t.Fatalf("runs.signals gave %v, told %v", scanned.err, scanned.told)
	}
	proposed := g.call(agentMomo, "lessons.propose", "write", lessonInput("knowledge", "data", orderID, policies))
	if len(proposed.told) != 1 || proposed.told[0]["tool"] != "baori/lessons-propose" {
		t.Fatalf("lessons.propose left %v (%v)", proposed.told, proposed.err)
	}
	refused := g.call(refund, "runs.signals", accessRead, map[string]any{keyAgent: refund})
	if refused.err == nil || outcomeOf(refused) == executed {
		t.Fatalf("a customer agent reached runs.signals: %v", refused.told)
	}
}

// @obligation AC-75
// TestMomoApplyOnceWired proposes a knowledge lesson from Momo's run, approves it in the one inbox and resumes the
// run: lessons.answered settles it and lessons.apply, reached through the ordinary tool path, makes it live as a new
// version that an agent's search finds, with lesson.applied on Momo's run naming its entry and version.
func TestMomoApplyOnceWired(t *testing.T) {
	g := wiredGuard(t, withApprovers(t))
	g.startMomo(t)
	id := g.propose(t, "knowledge", "data", orderID, policies)
	if l := g.lesson(t, id); l.State != learning.StateWaiting || l.Approval == "" {
		t.Fatalf("the proposal did not open in the inbox: %+v", l)
	}
	if applied := g.answered(t, id); outcomeOf(applied) != executed || g.lesson(t, id).State != learning.StateApplied {
		t.Fatalf("lessons.apply told %v: %s", applied.told, jsonOf(t, applied.output))
	}
	told := g.customs(t, momoRun, events.NameLessonApplied)
	if len(told) != 1 {
		t.Fatalf("lesson.applied was told %d times", len(told))
	}
	g.checkLive(t, told[0])
	if found := g.search(t, policies, "order id"); !livePassage(found, "", id) {
		t.Fatalf("an agent's search found %+v", found)
	}
}

// checkLive finds the entry and version lesson.applied names live in the entry's kept versions.
func (g *guard) checkLive(t *testing.T, told map[string]any) {
	t.Helper()
	placed, _ := told["placed"].([]any)
	where, _ := placedOne(placed)
	ref, err := hooks.ParseEntryRef(where.entry)
	if err != nil || where.version < 2 || ref.Set != policies {
		t.Fatalf("lesson.applied named %v (%v)", told, err)
	}
	versions, err := g.w.Versions.List(context.Background(), ref, 0)
	if err != nil || len(versions) == 0 {
		t.Fatalf("the entry keeps %+v (%v)", versions, err)
	}
	if live := versions[0]; live.Version != where.version || live.Provenance.State != hooks.StateApproved {
		t.Fatalf("the live version is %+v, lesson.applied named %d", live, where.version)
	}
}

type placement struct {
	entry   string
	version int
}

func placedOne(placed []any) (placement, bool) {
	if len(placed) != 1 {
		return placement{}, false
	}
	one, _ := placed[0].(map[string]any)
	entry, _ := one["entry"].(string)
	version, _ := one["version"].(float64)
	if version == 0 {
		n, _ := one["version"].(int)
		version = float64(n)
	}
	return placement{entry: entry, version: int(version)}, true
}

// @obligation AC-88
// TestAWholeMomoWeekOnceWired passes a week on an injected clock with every Momo tool and route mounted as serve mounts
// them, over the guard's own engine and plans, the licence read from the snapshot the Egret connector holds and Jira as
// the ticket connection. Only the edges are faked: the clock, the snapshot's signing key and Jira. At the schedule's
// hour Momo is ready for the switched-on agent, its run writes two proposals into the inbox, applies the approved
// knowledge lesson, opens the one Jira ticket of the agent lesson and keeps the weekly health report a week later.
func TestAWholeMomoWeekOnceWired(t *testing.T) {
	jiraEdge := &fakeJira{}
	g := wiredGuard(t, withApprovers(t), entitledSnapshot(t), onFakeJira(jiraEdge))
	g.now = time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	api := server.New(server.Options{})
	g.w.Mount(api, g.running(t, map[string]any{}, map[string]string{agentMomo: momoPlan, refund: refundPlan}))
	g.startMomo(t)
	g.switchOn(t)
	g.checkReady(t)
	knowledge := g.propose(t, "knowledge", "data", orderID, policies)
	change := g.propose(t, "rule", "ticket", "Stop a refund over 500 for a person to look at.", refund)
	if applied := g.answered(t, knowledge, change); g.lesson(t, knowledge).State != learning.StateApplied {
		t.Fatalf("lessons.apply gave %s", jsonOf(t, applied.output))
	}
	ticket, has, _ := g.ticketOf(change)
	if !has || ticket.Key != "PROJ-7" || ticket.Connection != jira || len(jiraEdge.created) != 1 {
		t.Fatalf("the agent lesson left %+v, Jira was asked %v", ticket, jiraEdge.created)
	}
	if summary, _ := jiraEdge.created[0]["summary"].(string); !strings.Contains(summary, change) {
		t.Fatalf("the Jira ticket does not name lesson %s: %q", change, summary)
	}
	g.now = g.now.Add(7 * 24 * time.Hour)
	if report := g.call(agentMomo, "report.weekly", accessRead, map[string]any{}); report.err != nil {
		t.Fatalf("report.weekly gave %v", report.err)
	}
	if _, kept, err := (learntable.Reports{D: g.cases().D}).Latest(context.Background(), tenant); !kept || err != nil {
		t.Fatalf("no weekly report was kept (%v)", err)
	}
}

// switchOn switches Momo on for the refund agent, as the setup does.
func (g *guard) switchOn(t *testing.T) {
	t.Helper()
	if err := (learntable.Switches{D: g.cases().D}).Set(context.Background(), tenant, learning.Switch{
		Agent: refund, On: true, By: approver, At: g.now,
	}); err != nil {
		t.Fatal(err)
	}
}

// checkReady finds the schedule due now and Momo ready for the refund agent.
func (g *guard) checkReady(t *testing.T) {
	t.Helper()
	due, err := momoswitch.Due(phasehwire.DefaultLearning().Schedule, g.now)
	if err != nil || !due {
		t.Fatalf("at the schedule's hour Momo was due %v (%v)", due, err)
	}
	ready := g.call(agentMomo, "momo.ready", accessRead, map[string]any{})
	if ready.err != nil || !strings.Contains(string(jsonOf(t, ready.output)), `"refund"`) {
		t.Fatalf("Momo was ready %s (%v)", jsonOf(t, ready.output), ready.err)
	}
}
