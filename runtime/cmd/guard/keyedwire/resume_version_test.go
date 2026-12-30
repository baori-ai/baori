package keyedwire

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	askThenSend = `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[` +
		`{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}},` +
		`{"id":"send","kind":"tool","tool":"mail.send","access":"read","timeout":"30s"}]}`
	firstDigest  = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	secondDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	schemaNow    = 14
	lead         = "lead"
)

// lambdas is the Lambda service as an async invoke of a version reaches it.
type lambdas struct {
	mu     sync.Mutex
	status int
	asked  []string
	names  []string
}

func (l *lambdas) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var body wakes.Payload
	_ = json.NewDecoder(r.Body).Decode(&body)
	l.asked, l.names = append(l.asked, r.URL.Query().Get("Qualifier")), append(l.names, body.Name)
	if l.status != http.StatusAccepted {
		w.Header().Set("X-Amzn-Errortype", noFunction)
	}
	w.WriteHeader(l.status)
}

func (l *lambdas) seen() ([]string, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.asked, l.names
}

// town is one run database, the Lambda service, and what a person pulled.
type town struct {
	t      *testing.T
	runs   store.Store
	lambda *lambdas
	url    string
	pulled map[string]bool
	unread error
}

// version is one published version of the guard over the town's run database.
type version struct {
	e        *engine.Engine
	worker   *workertest.Stub
	controls *controls.Service
	hands    Versions
}

func newTown(t *testing.T) *town {
	t.Helper()
	l := &lambdas{status: http.StatusAccepted}
	server := httptest.NewServer(l)
	t.Cleanup(server.Close)
	return &town{t: t, runs: memory.New(), lambda: l, url: server.URL, pulled: map[string]bool{}}
}

func (o *town) publish(number, digest string, schema int) version {
	o.t.Helper()
	clock, worker := scheduler.SystemClock{}, workertest.New()
	worker.On("send", workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{Output: map[string]any{"sent": true}}, nil
	}})
	service, err := controls.New(o.runs, clock)
	if err != nil {
		o.t.Fatal(err)
	}
	own := store.Origin{ReleaseDigest: digest, FunctionVersion: number, SchemaVersion: schema}
	e := engine.New(engine.Options{
		Store: storewire.Originated(o.runs, own), Worker: worker, Hub: events.NewHub(), Logger: slog.New(slog.DiscardHandler),
		Controls: service, Leases: &runlock.Leases{Store: o.runs, Holder: "guard_" + number, Clock: clock},
	})
	service.Effect(e.Effects())
	o.t.Cleanup(e.Close)
	env := map[string]string{
		"AWS_REGION": "eu-west-1", aws.EndpointKey: o.url, call.KeyAccess: "fake-access",
		call.KeySecret: "fake-secret", FunctionNameKey: "baori-guard", FunctionVersionKey: number,
	}
	hands := Versions{
		Own: own, Engine: e, Runs: o.runs, Clock: clock, Logger: slog.New(slog.DiscardHandler),
		Invoke: VersionInvoker(func(name string) string { return env[name] }, "AWS_REGION", nil),
		Pulled: func(_ context.Context, digest string) (bool, error) { return o.pulled[digest], o.unread },
	}
	e.HandOff(hands.Owns)
	return version{e: e, worker: worker, controls: service, hands: hands}
}

// waiting starts a run on a version that waits on an approval.
func (o *town) waiting(on version) (string, string) {
	o.t.Helper()
	p, err := plan.Decode(strings.NewReader(askThenSend))
	if err != nil {
		o.t.Fatal(err)
	}
	run, err := on.e.Start(engine.StartRequest{Plan: p, Input: map[string]any{}})
	if err != nil {
		o.t.Fatal(err)
	}
	on.e.Wait()
	pending, err := o.runs.PendingApprovals()
	if err != nil || len(pending) != 1 {
		o.t.Fatalf("want one approval waiting, got %v %v", pending, err)
	}
	return run, pending[0].ID
}

func (o *town) run(id string) store.Run {
	o.t.Helper()
	run, _, err := o.runs.LoadRun(id)
	if err != nil {
		o.t.Fatal(err)
	}
	return run
}

// parkedAs lists the reason of each run.parked event of a run.
func (o *town) parkedAs(id string) []string {
	o.t.Helper()
	found, err := o.runs.Events(id, 0)
	if err != nil {
		o.t.Fatal(err)
	}
	reasons := []string{}
	for _, e := range found {
		if e.Name == events.NameRunParked {
			reason, _ := e.Value["reason"].(string)
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

func approved() store.Answer {
	return store.Answer{By: lead, Decision: store.ApprovalApproved, Via: "email", Revision: 1}
}

// again resumes a run once more and does one sweep.
func (v version) again(t *testing.T, run string) {
	t.Helper()
	v.e.Resume(run)
	v.e.Wait()
	if err := v.e.ResumeLapsed(); err != nil {
		t.Fatal(err)
	}
	v.e.Wait()
}

// leftParked proves a run parked for no version, told so once, with so many invokes and no worker called.
func (o *town) leftParked(on version, run string, invokes int) {
	o.t.Helper()
	got := o.run(run)
	if got.Status != store.RunParked || got.Reason != events.ParkVersionUnavailable {
		o.t.Fatalf("the run is %s for %q", got.Status, got.Reason)
	}
	if asked, _ := o.lambda.seen(); len(asked) != invokes || len(on.worker.Calls()) != 0 {
		o.t.Fatalf("invoked %v, called %v", asked, on.worker.Calls())
	}
	if reasons := o.parkedAs(run); len(reasons) != 1 || reasons[0] != events.ParkVersionUnavailable {
		o.t.Fatalf("the run was told parked as %v", reasons)
	}
}

// AC-105: a run parked on version 1 while version 2 is live goes to version 1 once, however often its answer comes,
// and version 2 calls no worker and saves no step.
//
// @obligation AC-105
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC105AnAnsweredRunGoesOnceToTheVersionItStartedOnAndFinishesThere(t *testing.T) {
	o := newTown(t)
	one := o.publish("1", firstDigest, schemaNow)
	run, approval := o.waiting(one)
	two := o.publish("2", secondDigest, schemaNow)
	if _, err := two.e.Answer(approval, approved()); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	two.again(t, run)
	_, _ = two.e.Answer(approval, approved())
	asked, names := o.lambda.seen()
	if len(asked) != 1 || asked[0] != "1" {
		t.Fatalf("want one invoke of version 1, got %v", asked)
	}
	if calls := two.worker.Calls(); len(calls) != 0 {
		t.Fatalf("version 2 called the worker: %v", calls)
	}
	if _, steps, _ := o.runs.LoadRun(run); len(steps) != 1 || steps[0].Path != "ask" {
		t.Fatalf("version 2 saved a step: %+v", steps)
	}
	keyed := Wakes(slog.New(slog.DiscardHandler), answers{}, Versions{}.Keyed(), one.hands.Keyed())
	if err := keyed[wakes.ResumePrefix](t.Context(), names[0]); err != nil {
		t.Fatal(err)
	}
	one.e.Wait()
	two.e.Wait()
	if asked, _ = o.lambda.seen(); len(asked) != 1 || len(two.worker.Calls()) != 0 {
		t.Fatalf("the second answer invoked %v and called %v", asked, two.worker.Calls())
	}
	if got := o.run(run); got.Status != store.RunCompleted || got.FunctionVersion != "1" {
		t.Fatalf("version 1 left the run %s: %+v", got.Status, got)
	}
	if len(one.worker.CallsTo("/execute", "send")) != 1 {
		t.Fatalf("version 1 called %v", one.worker.Calls())
	}
	if err := one.hands.Resume(t.Context(), "resume-nothing"); err == nil {
		t.Fatal("a resume wake that names no run was taken")
	}
}

// AC-105: a run with no recorded version goes on on the live one, and so does one the live version started.
//
// @obligation AC-105
func TestAC105ARunWithNoRecordedVersionGoesOnLive(t *testing.T) {
	o := newTown(t)
	unnamed := o.publish("", "", 0)
	run, approval := o.waiting(unnamed)
	two := o.publish("2", secondDigest, schemaNow)
	if _, err := two.e.Answer(approval, approved()); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if asked, _ := o.lambda.seen(); o.run(run).Status != store.RunCompleted || len(asked) != 0 {
		t.Fatalf("the run is %s after %v", o.run(run).Status, asked)
	}
}

// AC-106: when no version may go on with a run it stays parked with its reason, and the live version leaves it alone.
//
// @obligation AC-106
func TestAC106ARunNoVersionMayGoOnWithStaysParkedAndTheLiveVersionLeavesItAlone(t *testing.T) {
	for name, set := range map[string]struct {
		change  func(*town)
		schema  int
		invokes int
	}{
		"missing version": {change: func(o *town) { o.lambda.status = http.StatusNotFound }, schema: schemaNow, invokes: 1},
		"pulled release":  {change: func(o *town) { o.pulled[firstDigest] = true }, schema: schemaNow},
		"other schema":    {change: func(*town) {}, schema: schemaNow + 1},
	} {
		t.Run(name, func(t *testing.T) {
			o := newTown(t)
			run, approval := o.waiting(o.publish("1", firstDigest, schemaNow))
			set.change(o)
			two := o.publish("2", secondDigest, set.schema)
			if _, err := two.e.Answer(approval, approved()); err != nil {
				t.Fatal(err)
			}
			two.e.Wait()
			o.leftParked(two, run, set.invokes)
			two.again(t, run)
			o.leftParked(two, run, set.invokes)
		})
	}
}

// AC-106: under a stop no version is invoked and the run is held; once a person releases it the run goes to its own
// version.
//
// @obligation AC-106
func TestAC106AStopInForceInvokesNoVersionAndItsReleaseHandsTheRunOver(t *testing.T) {
	o := newTown(t)
	run, approval := o.waiting(o.publish("1", firstDigest, schemaNow))
	two := o.publish("2", secondDigest, schemaNow)
	if _, err := two.controls.Apply(controls.Request{
		Action: store.ControlEmergencyStop, Who: lead, Reason: "a bad deploy", Revision: -1,
	}); err != nil {
		t.Fatal(err)
	}
	two.e.Resume(run)
	two.e.Wait()
	if asked, _ := o.lambda.seen(); len(asked) != 0 || o.run(run).Status != store.RunHeld {
		t.Fatalf("under the stop the run is %s after %v", o.run(run).Status, asked)
	}
	if _, err := two.controls.Apply(controls.Request{
		Action: store.ControlUndoEmergencyStop, Who: lead, Reason: "fixed", Revision: -1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := two.e.Effects().Release([]string{run}, lead); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if _, err := two.e.Answer(approval, approved()); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if asked, _ := o.lambda.seen(); len(asked) != 1 || len(two.worker.Calls()) != 0 {
		t.Fatalf("after the release: invoked %v, called %v", asked, two.worker.Calls())
	}
}

// AC-106: what cannot be read or reached parks nothing: the run stays running with its lease free for the next sweep.
//
// @obligation AC-106
func TestAC106AHandOverThatFailedIsTriedAgainByTheNextSweep(t *testing.T) {
	o := newTown(t)
	run, approval := o.waiting(o.publish("1", firstDigest, schemaNow))
	two := o.publish("2", secondDigest, schemaNow)
	o.unread = errors.New("the run database is away")
	if _, err := two.e.Answer(approval, approved()); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if asked, _ := o.lambda.seen(); len(asked) != 0 || o.run(run).Status != store.RunRunning {
		t.Fatalf("the run is %s after %v", o.run(run).Status, asked)
	}
	o.unread = nil
	if err := two.e.ResumeLapsed(); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if asked, _ := o.lambda.seen(); len(asked) != 1 || len(two.worker.Calls()) != 0 {
		t.Fatalf("the sweep invoked %v", asked)
	}
}

// AC-105: a hand-over waits while another process holds the run, leaves a run that ended meanwhile, and gives up when
// the work ends.
//
// @obligation AC-105
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC105AHandOverWaitsForTheRunAndLeavesOneThatEnded(t *testing.T) {
	o := newTown(t)
	run, _ := o.waiting(o.publish("1", firstDigest, schemaNow))
	two := o.publish("2", secondDigest, schemaNow)
	now := time.Now()
	lease := store.Lease{Scope: store.LeaseRun, Key: run, Holder: "guard_other", Until: now.Add(time.Minute)}
	if _, taken, err := o.runs.TakeLease(lease, now); err != nil || !taken {
		t.Fatal(taken, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*lookAgain/2)
	defer cancel()
	before := o.run(run)
	if !two.hands.Owns(ctx, before) || o.run(run).Status != store.RunWaiting {
		t.Fatal("the run was taken from the process that holds it")
	}
	ended := before
	ended.Status = store.RunStopped
	if err := o.runs.UpdateRun(ended); err != nil {
		t.Fatal(err)
	}
	if freed, err := o.runs.FreeLease(store.LeaseRun, run, "guard_other"); err != nil || !freed {
		t.Fatal(freed, err)
	}
	if !two.hands.Owns(t.Context(), before) {
		t.Fatal("a run of another version was not left alone")
	}
	if asked, _ := o.lambda.seen(); len(asked) != 0 || o.run(run).Status != store.RunStopped {
		t.Fatalf("a run that ended was handed over: %v", asked)
	}
}
