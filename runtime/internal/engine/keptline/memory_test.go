package keptline_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/keptline"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

type downDriver struct {
	*fake.Driver
}

func (downDriver) Get(context.Context, mwire.Key) (mwire.Record, bool, error) {
	return mwire.Record{}, false, errDown
}

func memoryStore(t *testing.T, driver mwire.Driver) *memorystep.Store {
	t.Helper()
	key := newKey(t)
	sealer, err := memory.NewSealer(key, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &memorystep.Store{Driver: driver, Name: fake.Name, Key: key, Sealer: sealer}
}

func aboutC42() map[string]wire.MapResponse {
	return map[string]wire.MapResponse{
		wire.PartAbout: {Input: c42, Reads: []string{"input.customerId"}},
		wire.PartWith:  {Input: map[string]any{topic: agent}, Reads: []string{"input.body"}},
	}
}

func TestAMemoryLineSeedsRemembersAndRecallsThroughTheHostOfItsRun(t *testing.T) {
	kept := memoryStore(t, fake.New())
	given := &answers{mapped: aboutC42(), fake: map[string]any{"records": map[string]any{
		"c-7": map[string]any{topic: "seeded"},
	}}}
	got := &seen{}
	remember := hostFor(memoryStep(plan.VerbRemember), granted(notes+":write"), given, got)
	remember.Memory = kept
	if res := keptline.Memory(context.Background(), remember); res.Status != events.StatusDone {
		t.Fatalf("remember: %s %s", res.Status, res.Error)
	}
	recall := hostFor(memoryStep(plan.VerbRecall), granted(notes+":read"), given, got)
	recall.Memory = kept
	res := keptline.Memory(context.Background(), recall)
	if res.Status != events.StatusDone || res.Output.(map[string]any)[topic] != agent {
		t.Fatalf("recall: %s %v %s", res.Status, res.Output, res.Error)
	}
	digest := memorytest.Digest(t, kept.Key, customer, c42)
	if len(got.tags) != 2 || got.tags[0] != customer+":"+digest || got.values[1]["step"] != recall.Ref {
		t.Errorf("the tags and the step of the events: %v %v", got.tags, got.values)
	}
	if recall.Hidden.Text(c42) != "hidden:"+customer {
		t.Errorf("the subject id is not hidden: %q", recall.Hidden.Text(c42))
	}
	reportsBoth(t, got.reports)
}

func reportsBoth(t *testing.T, reports []wire.ReportRequest) {
	t.Helper()
	if len(reports) != 2 || reports[0].Fields.(map[string]any)[topic] != agent ||
		reports[1].Fields.(map[string]any)[topic] != agent || reports[1].Agent != agent {
		t.Errorf("the reports: %+v", reports)
	}
}

func TestAMemoryLineIsRefusedWithoutItsGrantOrWithAFakeTheWorkerCannotGive(t *testing.T) {
	got := &seen{}
	refused := hostFor(memoryStep(plan.VerbRemember), granted(notes+":read"), &answers{}, got)
	failedWith(t, keptline.Memory(context.Background(), refused), notes+":write")
	unseeded := hostFor(memoryStep(plan.VerbRecall), granted(notes+":read"), &answers{fakeErr: errDown}, got)
	unseeded.Memory = memoryStore(t, fake.New())
	failedWith(t, keptline.Memory(context.Background(), unseeded), errDown.Error())
}

func TestAMemoryLineFailsWhenTheWorkerCannotMapItsAboutOrItsWith(t *testing.T) {
	for _, part := range []string{wire.PartAbout, wire.PartWith} {
		given := &answers{mapped: aboutC42(), mapErr: map[string]error{part: errDown}}
		host := hostFor(memoryStep(plan.VerbRemember), granted(notes+":write"), given, &seen{})
		host.Memory = memoryStore(t, fake.New())
		failedWith(t, keptline.Memory(context.Background(), host), errDown.Error())
	}
}

func TestAMemoryStoreThatDoesNotAnswerIsAWorkerNoAnswerAndAMissingStoreIsNot(t *testing.T) {
	host := hostFor(memoryStep(plan.VerbRecall), granted(notes+":read"), &answers{mapped: aboutC42()}, &seen{})
	host.Memory = memoryStore(t, downDriver{fake.New()})
	host.Memory.Real = true
	res := keptline.Memory(context.Background(), host)
	failedWith(t, res, errDown.Error())
	if !strings.Contains(res.Error, wire.ErrNoAnswer.Error()) {
		t.Errorf("a store that does not answer: %s", res.Error)
	}
	host.Memory = nil
	res = keptline.Memory(context.Background(), host)
	failedWith(t, res, memorystep.ErrNoStore.Error())
}

func TestALiveForgetReportsNothingAndATagThatFailsFailsTheRun(t *testing.T) {
	got := &seen{}
	host := hostFor(memoryStep(plan.VerbForget), granted(notes+":write"), &answers{
		mapped: aboutC42(), tagErr: errDown,
	}, got)
	host.Memory, host.Live = memoryStore(t, fake.New()), true
	if res := keptline.Memory(context.Background(), host); res.Status != events.StatusDone {
		t.Fatalf("forget: %s", res.Error)
	}
	if len(got.reports) != 0 || len(got.failed) != 1 || !strings.Contains(got.failed[0].Error(), "tagging") {
		t.Errorf("reports %v, failures %v", got.reports, got.failed)
	}
}

func TestAReportTheWorkerDoesNotTakeIsLoggedAndTheLineGoesOn(t *testing.T) {
	got := &seen{}
	host := hostFor(memoryStep(plan.VerbForget), granted(notes+":write"), &answers{
		mapped: aboutC42(), reportErr: errDown,
	}, got)
	host.Memory = memoryStore(t, fake.New())
	if res := keptline.Memory(context.Background(), host); res.Status != events.StatusDone {
		t.Fatalf("forget: %s", res.Error)
	}
	if got.reports[0].Fields != nil || !strings.Contains(got.logs.String(), "did not take a report") {
		t.Errorf("report %+v, log %q", got.reports, got.logs.String())
	}
}

func TestAReportErrorIsLoggedThroughTheRunsHidingAndNeverCarriesTheSubjectID(t *testing.T) {
	got := &seen{}
	host := hostFor(memoryStep(plan.VerbForget), granted(notes+":write"), &answers{
		mapped: aboutC42(), reportErr: fmt.Errorf("the worker refused the report about %s", c42),
	}, got)
	host.Memory = memoryStore(t, fake.New())
	if res := keptline.Memory(context.Background(), host); res.Status != events.StatusDone {
		t.Fatalf("forget: %s", res.Error)
	}
	logs := got.logs.String()
	if strings.Contains(logs, c42) || !strings.Contains(logs, "the worker refused the report about hidden:customer") {
		t.Errorf("log %q", logs)
	}
}
