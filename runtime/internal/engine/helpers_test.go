package engine_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema/schematest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

type countingIDs struct {
	next atomic.Int64
}

func (c *countingIDs) Hex(size int) string {
	return fmt.Sprintf("%0*x", size*2, c.next.Add(1))
}

type bench struct {
	t      *testing.T
	stub   *workertest.Stub
	store  store.Store
	hub    *events.Hub
	ids    *countingIDs
	engine *engine.Engine
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{t: t, stub: workertest.New(), store: storetest.Open(t), hub: events.NewHub(), ids: &countingIDs{}}
	b.engine = b.newEngine(engine.ModeFakes)
	return b
}

const (
	shopFolder     = "../../../examples/acme-shop/agents"
	benchKey       = "bench key"
	customerIDRead = "input.customerId"
	lastTopicKey   = "lastTopic"
	currencyKey    = "currency"
	refundTopic    = "refund"
	topicRead      = "type"
)

func (b *bench) newEngine(mode string) *engine.Engine {
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: mode, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Approvers: approverstest.Shop(),
		Memory: &memorystep.Store{
			Driver: memoryfake.New(), Name: memoryfake.Name, Key: []byte(benchKey), Real: mode == engine.ModeLive,
		},
		Knowledge: &knowledgestep.Store{
			Driver: knowledgefake.New(), Name: knowledgefake.Name, Folders: os.DirFS(shopFolder),
		},
	})
}

// inBubble runs a test on the fake clock of testing/synctest, with a fresh bench.
func inBubble(t *testing.T, body func(b *bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		defer b.engine.Close()
		body(b)
	})
}

const planHead = `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[`

func planOf(t *testing.T, steps ...string) *plan.Plan {
	t.Helper()
	return decodePlan(t, planHead+strings.Join(steps, ",")+`]}`)
}

// refusedAtLoad holds that loading refuses a plan for its bindings, so no run of it can start.
func refusedAtLoad(t *testing.T, steps ...string) {
	t.Helper()
	_, err := plan.Decode(strings.NewReader(planHead + strings.Join(steps, ",") + `]}`))
	if !errors.Is(err, plan.ErrBinds) {
		t.Errorf("got %v, want the plan refused for its bindings", err)
	}
}

func decodePlan(t *testing.T, text string) *plan.Plan {
	t.Helper()
	p, err := plan.Decode(strings.NewReader(text))
	if err != nil {
		t.Fatalf("decoding the plan: %v", err)
	}
	return p
}

func (b *bench) start(p *plan.Plan, input any) string {
	b.t.Helper()
	runID, err := b.engine.Start(engine.StartRequest{Plan: p, Input: input})
	if err != nil {
		b.t.Fatalf("starting the run: %v", err)
	}
	return runID
}

// runToRest starts a run and waits until it has finished or paused.
func (b *bench) runToRest(p *plan.Plan, input any) string {
	b.t.Helper()
	runID := b.start(p, input)
	b.engine.Wait()
	return runID
}

func (b *bench) events(runID string) []events.Event {
	b.t.Helper()
	found, err := b.store.Events(runID, 0)
	if err != nil {
		b.t.Fatalf("reading events: %v", err)
	}
	return found
}

func (b *bench) status(runID string) string {
	b.t.Helper()
	run, _, err := b.store.LoadRun(runID)
	if err != nil {
		b.t.Fatalf("loading the run: %v", err)
	}
	return run.Status
}

func (b *bench) stepResult(runID, path string) store.StepResult {
	b.t.Helper()
	_, steps, err := b.store.LoadRun(runID)
	if err != nil {
		b.t.Fatalf("loading the run: %v", err)
	}
	for _, step := range steps {
		if step.Path == path {
			return step
		}
	}
	b.t.Fatalf("no result at path %s", path)
	return store.StepResult{}
}

func eventSchema(t *testing.T) *schematest.Events {
	t.Helper()
	root := os.DirFS("../../../packages/contract/schema")
	eventsDoc, err := fs.ReadFile(root, "events.json")
	if err != nil {
		t.Fatalf("reading events.json: %v", err)
	}
	planDoc, err := fs.ReadFile(root, "plan.json")
	if err != nil {
		t.Fatalf("reading plan.json: %v", err)
	}
	compiled, err := schematest.CompileEvents(eventsDoc, planDoc)
	if err != nil {
		t.Fatalf("compiling events.json: %v", err)
	}
	return compiled
}

// expectValidStream checks the stream is numbered 1..n with no gap and every event matches events.json.
func (b *bench) expectValidStream(runID string) {
	b.t.Helper()
	compiled := eventSchema(b.t)
	for i, event := range b.events(runID) {
		if event.Seq != i+1 {
			b.t.Errorf("event %d: got seq %d, want %d", i, event.Seq, i+1)
		}
		data, err := json.Marshal(event)
		if err != nil {
			b.t.Fatalf("encoding event: %v", err)
		}
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			b.t.Fatalf("decoding event: %v", err)
		}
		if problems := compiled.Validate(decoded); len(problems) != 0 {
			b.t.Errorf("%s: got problems %v, want none", data, problems)
		}
	}
}

func startedPaths(found []events.Event) []string {
	paths := []string{}
	for _, event := range found {
		if event.Type == events.TypeStepStarted {
			paths = append(paths, event.StepName)
		}
	}
	return paths
}

func named(found []events.Event, name string) []events.Event {
	matching := []events.Event{}
	for _, event := range found {
		if event.Type == events.TypeCustom && event.Name == name {
			matching = append(matching, event)
		}
	}
	return matching
}

func typed(found []events.Event, eventType string) []events.Event {
	matching := []events.Event{}
	for _, event := range found {
		if event.Type == eventType {
			matching = append(matching, event)
		}
	}
	return matching
}

func lastEvent(t *testing.T, found []events.Event) events.Event {
	t.Helper()
	if len(found) == 0 {
		t.Fatalf("got no events")
	}
	return found[len(found)-1]
}

func finishedStatus(t *testing.T, found []events.Event, path string) string {
	t.Helper()
	status := ""
	for _, event := range typed(found, events.TypeStepFinished) {
		if event.StepName == path {
			status = event.Status
		}
	}
	if status == "" {
		t.Fatalf("no STEP_FINISHED for %s", path)
	}
	return status
}

func decodeRaw(t *testing.T, raw []byte, into any) {
	t.Helper()
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("decoding a recorded request: %v", err)
	}
}

func expect[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

const (
	orderTotalRead = "order.total"
	busyMessage    = "busy"
	amountKey      = "amount"
	brokenMessage  = "broken"
	orderKey       = "orderId"
	personName     = "sara"
	customerID     = "c-77"
	customerKey    = "customerId"
	totalKey       = "total"
	customerName   = "Nadia"
)

func asText(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}
	return string(data)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}
