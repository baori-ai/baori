package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

// noResolver refuses every name, so an inline delivery attempt in a test never leaves the machine.
type noResolver struct{}

func (noResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errors.New("no names resolve in this test")
}

// keyedRecorder is the engine as the keyed wakes reach it, giving each wake the error it is told to.
type keyedRecorder struct {
	branch, waitDue error
	names           []string
}

func (k *keyedRecorder) HandleBranch(_ context.Context, name string) error {
	k.names = append(k.names, name)
	return k.branch
}

func (k *keyedRecorder) WaitDue(_ context.Context, name string) error {
	k.names = append(k.names, name)
	return k.waitDue
}

func keyedName(t *testing.T, name string, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func branchWakeName(t *testing.T, run string) string {
	t.Helper()
	wake, err := wakes.ForBranch(wakes.BranchKey{Run: run, Group: "both", Branch: 0}, slotAt(9))
	return keyedName(t, wake.Name, err)
}

func waitDueName(t *testing.T, run string) string {
	t.Helper()
	wake, err := wakes.ForWaitDeadline(wakes.StepKey{Run: run, Path: "wait", Attempt: 1}, slotAt(9))
	return keyedName(t, wake.Name, err)
}

// AC-63 (SV-9A): the keyed map routes each branch wake to the engine's branch handler and each waitFor deadline to
// its deadline handler beside the delivery handlers, and each writes one log line naming the run, the wake and how it
// ended; a refused branch answers handled, so Lambda does not deliver it again, and a failed one gives its error.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63TheKeyedWakesReachTheBranchDeadlineAndDeliveryHandlersAndLogEachWithItsRun(t *testing.T) {
	logs := &lockedBuffer{}
	refused := &keyedRecorder{branch: engine.ErrBranchRefused, waitDue: errors.New("the store is down")}
	delivered := []string{}
	keyed := keyedWakes(slogTo(logs), refused, map[string]keyHandler{
		wakes.DeliverPrefix: func(_ context.Context, name string) error {
			delivered = append(delivered, name)
			return nil
		},
	})
	branch, deadline := branchWakeName(t, "run_a"), waitDueName(t, "run_b")
	deliver := wakes.DeliveryWake("run_c", 1, slotAt(9)).Name
	results := []error{
		keyed[wakes.BranchPrefix](context.Background(), branch),
		keyed[wakes.WaitDeadlinePrefix](context.Background(), deadline),
		keyed[wakes.DeliverPrefix](context.Background(), deliver),
	}
	if results[0] != nil || results[1] == nil || results[2] != nil || len(delivered) != 1 || len(refused.names) != 2 {
		t.Fatalf("the keyed wakes gave %v, delivered %v, reached %v", results, delivered, refused.names)
	}
	for _, line := range []string{
		`"runId":"run_a","wake":"` + branch + `","outcome":"refused"`,
		`"runId":"run_b","wake":"` + deadline + `","outcome":"failed"`,
		`"runId":"run_c","wake":"` + deliver + `","outcome":"handled"`,
	} {
		if !strings.Contains(logs.String(), line) {
			t.Errorf("no line %s in %s", line, logs.String())
		}
	}
	if strings.Contains(logs.String(), "the store is down") {
		t.Error("the keyed log line holds an error's text")
	}
}

// AC-63 (SV-9A): through the guard wake wiring a branch wake naming a run this workspace does not hold is refused by
// the engine and answered swept with one log line, so Lambda's async retry does not deliver it again.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63GuardWakeAnswersABranchWakeForAnotherWorkspaceSweptAndLogsItRefused(t *testing.T) {
	g := deliveryGuard(t)
	name := branchWakeName(t, "run_elsewhere")
	outcome, err := g.wake(wakes.Wake{Kind: wakes.KindSweep, Name: name, At: slotAt(9)}, slotAt(9))
	if outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("guard wake gave %s %v", outcome, err)
	}
	if !strings.Contains(g.logs.String(), `"runId":"run_elsewhere","wake":"`+name+`","outcome":"refused"`) {
		t.Errorf("the guard log is %s", g.logs.String())
	}
}

// startFenced wires the guard as serve does with a fence that resolves no name, and gives what it opened.
func (g *wakeGuard) startFenced() (kept, *engine.Engine, http.Handler) {
	g.t.Helper()
	s := g.serving()
	s.fence = connections.Fence{Resolver: noResolver{}}
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		g.t.Fatalf("start: %v", err)
	}
	return opened, e, api.Handler()
}

// AC-63 (SV-9A): through the serve wiring a run that ends tries its first delivery inline at once, and an attempt
// that does not go is left pending at attempt 1 for the armed wake, logged once with its run.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63ThroughTheServeWiringTheFirstDeliveryIsTriedInlineAndLeftToTheWakeWhenItFails(t *testing.T) {
	g := deliveryGuard(t)
	runID := g.startDelivering()
	if !strings.Contains(g.logs.String(), "inline delivery attempt left to the wake") ||
		!strings.Contains(g.logs.String(), `"runId":"`+runID+`"`) {
		t.Errorf("no inline attempt was logged: %s", g.logs.String())
	}
	g.armed(wakes.DeliverPrefix + runID + "-")
	if run := g.runAt(runID); run.Delivery == nil || run.Delivery.State != store.DeliveryPending ||
		run.Delivery.Attempts != 1 {
		t.Errorf("after the inline attempt the delivery is %+v", run.Delivery)
	}
}

// AC-63 (SV-9A): through the serve wiring the owner's resend route is mounted behind the owner check with no step-up:
// a failed delivery is sent again for the dev key, and a caller with no key is refused before it.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63ThroughTheServeWiringTheOwnerResendsAFailedDeliveryAndNoOneElseReachesIt(t *testing.T) {
	g := deliveryGuard(t)
	runID := g.startDelivering()
	wake := g.armed(wakes.DeliverPrefix + runID + "-")
	writeFile(t, ".baori/entries.json", routesOf(deliverRoute))
	if outcome, err := g.wake(wake, wake.At); outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("guard wake gave %s %v", outcome, err)
	}
	writeFile(t, ".baori/entries.json", hooksDeclared)
	opened, e, api := g.startFenced()
	path := strings.Replace(strings.TrimPrefix(delivery.ResendPattern, "POST "), "{id}", runID, 1)
	stranger := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, nil)
	stranger.Header.Set("Content-Type", "application/json")
	stranger.RemoteAddr, stranger.Host = deliveryCaller, guardHost
	refused := httptest.NewRecorder()
	api.ServeHTTP(refused, stranger)
	resent := apiPost(api, path, "")
	e.Close()
	_ = opened.Close()
	if resent.Code != http.StatusAccepted || !strings.Contains(resent.Body.String(), `"resend":1`) {
		t.Fatalf("the owner's resend gave %d %s", resent.Code, resent.Body.String())
	}
	if refused.Code != http.StatusUnauthorized && refused.Code != http.StatusForbidden {
		t.Errorf("a caller with no key got %d %s", refused.Code, refused.Body.String())
	}
	if run := g.runAt(runID); run.Delivery == nil || run.Delivery.State != store.DeliveryPending {
		t.Errorf("after the resend the delivery is %+v", run.Delivery)
	}
}

// AC-63 (SV-9A), AC-65 unchanged: a server gives no invocation seam, so its branches stay in one process; on Lambda
// the seam is an async invoke of the function's own unqualified name, signed, through the endpoint seam, answered 202.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63BranchWakesAreAnAsyncSelfInvokeOnLambdaAndNoneOnAServer(t *testing.T) {
	var mu sync.Mutex
	var got *http.Request
	var body string
	lambda := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		got, body = r, string(data)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer lambda.Close()
	env := map[string]string{
		keyRegion: sampleRegion, aws.EndpointKey: lambda.URL, call.KeyAccess: "fake-access", call.KeySecret: "fake-secret",
	}
	if branchWakesOf(serving{env: func(name string) string { return env[name] }}) != nil {
		t.Fatal("a guard off Lambda has an invocation seam")
	}
	env[keyFunctionVersion] = "7"
	invoker := branchWakesOf(serving{env: with(env, keyFunctionName, "baori-guard")})
	wake, err := wakes.ForBranch(wakes.BranchKey{Run: "run_a", Group: "both", Branch: 1}, slotAt(9))
	if err != nil || invoker == nil {
		t.Fatalf("no seam on Lambda: %v", err)
	}
	if err := invoker.Invoke(context.Background(), wake); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !invokedAsBranch(got, "baori-guard", "7") {
		t.Fatalf("the invoke was %s %v", got.URL.Path, got.Header)
	}
	if parsed, err := wakes.Parse([]byte(body)); err != nil || parsed.Name != wake.Name {
		t.Errorf("the event body %s read back as %+v, %v", body, parsed, err)
	}
}

// invokedAsBranch says whether a request is a signed async invoke of the function's version given.
func invokedAsBranch(got *http.Request, function, version string) bool {
	return got.URL.Path == "/2015-03-31/functions/"+function+"/invocations" &&
		got.URL.Query().Get("Qualifier") == version && got.Header.Get(invocationHeader) == "Event" &&
		strings.HasPrefix(got.Header.Get("Authorization"), "AWS4-HMAC-SHA256")
}

// AC-63 (SV-9A): on Azure, Google Cloud and DigitalOcean guard wake runs under --wakes held unless told, takes --due,
// and refuses --store memory, which keeps no wakes.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63GuardWakeHoldsItsWakesInTheStoreOnACloudInstall(t *testing.T) {
	cloud := func(name string) string { return map[string]string{keyTargetSetting: targetDigitalOcean}[name] }
	if wakesModeOf(cloud) != wakesHeld || wakesModeOf(func(string) string { return "" }) != wakesEventBridge {
		t.Fatal("the --wakes guard wake runs under does not follow the target")
	}
	options, err := parseCommand(wakeCommandName, []string{"--wakes", wakesHeld, "--due"})
	if err != nil || !options.due {
		t.Fatalf("guard wake --due gave %+v, %v", options, err)
	}
	options.store = storeMemory
	if err := checkWakesStore(serving{options: options}); err == nil {
		t.Error("--wakes held ran on --store memory")
	}
}

// AC-63 (SV-9A), AC-56: the held table is made on start and guard wake --due fires a wake armed into it once.
//
// @obligation SV-9A
// @obligation AC-63
func TestAC63GuardWakeDueFiresTheHeldWakesOfACloudInstallOnce(t *testing.T) {
	g := deliveryGuard(t)
	g.options.wakes, g.options.due, g.recorder = wakesHeld, true, nil
	s := g.serving()
	if err := checkWakesStore(s); err != nil {
		t.Fatal(err)
	}
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	if err := startHeld(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	sweep := wakes.Wake{Kind: wakes.KindSweep, Name: "sweep-daily", At: slotAt(9).Add(-time.Minute)}
	if err := (held.Scheduler{Store: s.held, Now: g.clock.Now}).Once(context.Background(), sweep); err != nil {
		t.Fatal(err)
	}
	_ = opened.Close()
	if outcome, err := handleWake(context.Background(), g.serving(), wakes.Wake{}); err != nil {
		t.Fatalf("guard wake --due gave %s %v", outcome, err)
	}
	logs := g.logs.String()
	if !strings.Contains(logs, "held wakes fired") || !strings.Contains(logs, `"wake":"sweep-daily"`) {
		t.Errorf("the guard log is %s", logs)
	}
}

// AC-15: a guard Lambda did not name a version for leaves the qualifier off, so the invoke reaches the unqualified
// function rather than a made-up version.
//
// @obligation AC-15
func TestAC15ABranchWakeWithNoFunctionVersionCarriesNoQualifier(t *testing.T) {
	if got := (selfInvoker{}).qualifier(); got != nil {
		t.Fatalf("no version gave the query %v", got)
	}
	if got := (selfInvoker{version: "12"}).qualifier().Get("Qualifier"); got != "12" {
		t.Fatalf("version 12 gave the qualifier %q", got)
	}
}
