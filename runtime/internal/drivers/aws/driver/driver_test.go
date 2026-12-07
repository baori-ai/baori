package driver_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// @obligation AC-69
func TestAwsDriverPassesDrivertest(t *testing.T) {
	drivertest.Run(t, func(t drivertest.T) drivertest.Setup {
		fake := newFakeAWS(t.(*testing.T))
		trusted := drivertest.NewSigner(t)
		h := newHarness(t, fake.url, trusted, scheduler.NewManualClock(noon()))
		return h.setup(t, trusted, company)
	})
}

// @obligation AC-68
//
//nolint:gocognit,gocyclo // one scenario, read top to bottom
func TestAttachEnvironmentCreatesTaggedResources(t *testing.T) {
	fake := newFakeAWS(t)
	if _, _, err := attached(t, fake); err != nil {
		t.Fatalf("attaching: %v", err)
	}
	if _, _, err := attached(t, fake); err != nil {
		t.Fatalf("attaching again: %v", err)
	}
	held := fake.functions[envID()]
	if held == nil || held.config["PackageType"] != "Image" || held.config["VpcConfig"] != nil {
		t.Fatalf("the function is %+v, want a container image with no VpcConfig", held)
	}
	if !strings.Contains(fake.lifecycle[envID()+"-"+account], "<AbortIncompleteMultipartUpload>") {
		t.Fatalf("the bucket's lifecycle is %q", fake.lifecycle[envID()+"-"+account])
	}
	if fake.secrets["baori/"+envID()+"/BAORI_MEMORY_KEY"] != memoryKey || len(fake.apis) != 2 ||
		fake.groups[envID()] != 2 || len(fake.roles) != 3 {
		t.Fatalf("the attach made %d secrets, %d APIs, the group %d times and %d roles", len(fake.secrets),
			len(fake.apis), fake.groups[envID()], len(fake.roles))
	}
	protocols := map[string]bool{}
	for _, api := range fake.apis {
		protocols[api["protocolType"].(string)] = true
	}
	if !protocols["HTTP"] || !protocols["WEBSOCKET"] {
		t.Fatalf("the APIs are %v, want an HTTP front door and a WebSocket API", protocols)
	}
	kinds := map[string]bool{}
	for arn, tags := range fake.tagged {
		if tags[driver.TagManaged] != "true" || tags["owner"] != company || tags[driver.TagEnvironment] != envID() {
			t.Fatalf("%s carries %v, want the managed, environment and location tags", arn, tags)
		}
		kinds[driver.KindOf(arn)] = true
	}
	for _, kind := range []string{"lambda:function", "s3", "dynamodb:table", "secretsmanager:secret", "apigateway:apis"} {
		if !kinds[kind] {
			t.Fatalf("no tagged %s among %v", kind, kinds)
		}
	}
}

type sweeper struct {
	finished map[string]bool
	settled  int
}

func (s *sweeper) ExpireDue() error {
	for _, done := range s.finished {
		if !done {
			s.settled++
		}
	}
	return nil
}

// @obligation AC-66
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestScheduleNamesIdempotent(t *testing.T) {
	fake := newFakeAWS(t)
	h, ref, err := attached(t, fake)
	if err != nil {
		t.Fatal(err)
	}
	approval := store.Approval{ID: "appr-1", RunID: "run-1", ExpiresAt: noon().Add(time.Hour)}
	expiry := wakes.ForApproval(approval)[0]
	wake := drivers.Wake{ID: expiry.Name, Kind: drivers.WakeOnce, Target: approval.RunID, At: expiry.At}
	for range 2 {
		if err := h.driver.Schedule(context.Background(), ref, wake); err != nil {
			t.Fatalf("scheduling: %v", err)
		}
	}
	if len(fake.schedules) != 1 || fake.schedules[expiry.Name] == nil || driver.ScheduleName(wake.ID) != expiry.Name {
		t.Fatalf("registering twice left %d schedules, want one named %s", len(fake.schedules), expiry.Name)
	}
	target, _ := fake.schedules[expiry.Name]["Target"].(map[string]any)
	input, _ := target["Input"].(string)
	var payload wakes.Payload
	_ = json.Unmarshal([]byte(input), &payload)
	if payload.At != eventbridge.ScheduledTime {
		t.Fatalf("the schedule's input carries the time %q, not the scheduler's own", payload.At)
	}
	payload.At = "2026-11-21T13:00:00Z"
	delivered, _ := json.Marshal(payload)
	fired, err := wakes.Parse(delivered)
	if err != nil || fired.Kind != wakes.KindSweep || fired.Name != expiry.Name {
		t.Fatalf("the fired wake reads %+v %v", fired, err)
	}
	finished := &sweeper{finished: map[string]bool{approval.RunID: true}}
	handler := wakes.Handler{Sweep: finished, Now: noon, Logger: slog.New(slog.DiscardHandler)}
	if outcome, err := handler.Handle(context.Background(), fired); err != nil || finished.settled != 0 {
		t.Fatalf("a late firing after its run finished gave %s %v and settled %d", outcome, err, finished.settled)
	}
	if err := h.driver.Unschedule(context.Background(), ref, wake.ID); err != nil || len(fake.schedules) != 0 {
		t.Fatalf("unscheduling left %d: %v", len(fake.schedules), err)
	}
	if err := h.driver.Unschedule(context.Background(), ref, wake.ID); err != nil {
		t.Fatalf("unscheduling a wake already gone: %v", err)
	}
	long := strings.Repeat("x", 80)
	name := driver.ScheduleName(long)
	if len(name) > wakes.NameLimit || name == long || driver.ScheduleName(long) != name {
		t.Fatalf("a long id is armed as %q", name)
	}
}
