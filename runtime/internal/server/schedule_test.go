package server_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const waitingAgent = "waiting"

func scheduledSite(t *testing.T) (*site, entries.Route) {
	t.Helper()
	s, source, _ := routedSite(t)
	s.files["waiting.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"waiting","version":"1.0.0","steps":[` +
		`{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}]}`)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	route := entries.Route{
		Kind: entries.KindSchedule, Address: "hourly UTC", Agent: waitingAgent, File: "entries/agents.ts",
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
