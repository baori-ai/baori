package server_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const policiesName = "policies"

const hourlyUTC = "hourly UTC"

const waitingAgent = "waiting"

func scheduledSite(t *testing.T) (*site, entries.Route) {
	t.Helper()
	s, source, _ := routedSite(t)
	s.files["waiting.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"waiting","version":"1.0.0","steps":[` +
		`{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}]}`)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	route := entries.Route{
		Kind: entries.KindSchedule, Address: hourlyUTC, Agent: waitingAgent, File: "entries/agents.ts",
		Auth: entries.Auth{Kind: entries.AuthKey}, Schedule: &entries.Schedule{Cadence: "hourly", Zone: "UTC"},
	}
	table := *source.Table()
	table.Routes = append(table.Routes, route)
	source.Set(&table)
	return s, route
}

func TestAC8AScheduledRunRecordsTheScheduleAsActorAndEntry(t *testing.T) {
	s, route := scheduledSite(t)
	scheduled := s.server.Scheduled()
	if got := scheduled.Routes(); len(got) != 1 || got[0].Agent != waitingAgent {
		t.Fatalf("got %+v, want the waiting schedule", got)
	}
	if scheduled.StillGoing(route) {
		t.Error("a schedule with no run is still going")
	}
	if err := scheduled.StartScheduled(route); err != nil {
		t.Fatal(err)
	}
	s.engine.Wait()
	runs, err := s.store.Runs("")
	if err != nil || len(runs) != 1 {
		t.Fatalf("got %v, %v", runs, err)
	}
	expect(t, "actor", runs[0].Actor, events.Actor{Kind: events.ActorSystem, Name: "schedule:waiting"})
	stream, err := s.store.Events(runs[0].ID, 0)
	if err != nil || len(stream) == 0 {
		t.Fatalf("got %v, %v", stream, err)
	}
	first := stream[0]
	expect(t, "entry", first.Entry, "schedule hourly UTC")
	expect(t, "still going", scheduled.StillGoing(route), true)
}

func TestAC35ASkippedTimeShowsInTheRunListWithItsReason(t *testing.T) {
	s, route := scheduledSite(t)
	s.server.Scheduled().Skip(route, time.Date(2026, 11, 7, 6, 0, 0, 0, time.UTC), "the run before is still going")
	runs, err := s.store.Runs(store.RunSkipped)
	if err != nil || len(runs) != 1 || runs[0].Reason != "the run before is still going" {
		t.Fatalf("got %+v, %v", runs, err)
	}
	listed := s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK)
	if !strings.Contains(listed, `"state":"skipped"`) {
		t.Errorf("got %s, want the skipped run listed", listed)
	}
	if err := s.server.Scheduled().StartScheduled(entries.Route{Kind: entries.KindSchedule, Agent: "nobody"}); err == nil {
		t.Error("a schedule of an unknown agent started")
	}
}

func TestAC7AC52ASyncRouteSyncsItsSetOnTheClockAndASyncStillRunningSkipsTheTime(t *testing.T) {
	var logs bytes.Buffer
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	set := &plan.Step{
		ID: policiesName, Kind: plan.KindKnowledge, Set: policiesName, Verb: plan.VerbSearch, DataClass: "internal",
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: "knowledge/policies"}},
	}
	service := &syncs.Service{
		Driver: knowledgefake.New(), Audit: slog.New(slog.NewJSONHandler(&logs, nil)),
		Folders: fstest.MapFS{"knowledge/policies/returns.md": &fstest.MapFile{
			Data: []byte("# Returns\n\nWithin 30 days.\n"), ModTime: at,
		}},
		Sets: func(name string) (*plan.Step, bool) { return set, name == policiesName },
	}
	source := entries.NewSource("")
	route := entries.Route{
		Kind: entries.KindSync, Set: policiesName, Address: hourlyUTC, Agent: agentName, File: "entries/sync.ts",
		Auth: entries.Auth{Kind: entries.AuthKey}, Schedule: &entries.Schedule{Cadence: "hourly", Zone: "UTC"},
	}
	source.Set(&entries.Table{Routes: []entries.Route{route}})
	s := newSiteWith(t, func(o *server.Options) { o.Syncs, o.Entries = service, source })
	scheduled := s.server.Scheduled()
	if got := scheduled.Routes(); len(got) != 1 || got[0].Kind != entries.KindSync {
		t.Fatalf("got %+v, want the sync route", got)
	}
	if scheduled.StillGoing(route) {
		t.Error("a sync that is not running is still going")
	}
	if err := scheduled.StartScheduled(route); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), `"trigger":"schedule"`) || !strings.Contains(logs.String(), `"documents":1`) {
		t.Fatalf("the scheduled sync was not audited: %s", logs.String())
	}
	if err := scheduled.StartScheduled(entries.Route{Kind: entries.KindSync, Set: "other"}); err == nil {
		t.Error("a sync of an unknown set started")
	}
	none := newSiteWith(t, func(o *server.Options) { o.Entries = source })
	if got := none.server.Scheduled().Routes(); len(got) != 0 {
		t.Errorf("a guard with no knowledge store routes %+v", got)
	}
}
