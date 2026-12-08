package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// gatedArmer holds a route's repeat once gated, until the test releases it, as a slow scheduler would.
type gatedArmer struct {
	*wakestest.Recorder
	gated   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (a *gatedArmer) Repeat(ctx context.Context, wake wakes.Wake, cadence entries.Schedule) error {
	if wake.Kind != wakes.KindRoute || !a.gated.Load() {
		return a.Recorder.Repeat(ctx, wake, cadence)
	}
	a.entered <- struct{}{}
	<-a.release
	return errors.New("throttled")
}

func aReloadArmsInServesOwnGoroutineSoASlowArmDelaysNoRunStart(t *testing.T, g *wakeGuard) {
	t.Helper()
	armer := &gatedArmer{Recorder: g.recorder, entered: make(chan struct{}), release: make(chan struct{})}
	s := g.serving()
	s.wakes = armer
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	ctx, cancel := context.WithCancel(context.Background())
	var owner sync.WaitGroup
	defer owner.Wait()
	defer cancel()
	if err := startTimers(ctx, &owner, s, e, api); err != nil {
		t.Fatal(err)
	}
	armer.gated.Store(true)
	reloaded, started := make(chan int, 1), make(chan int, 1)
	owner.Go(func() { reloaded <- apiPost(api.Handler(), "/api/reload", "").Code })
	<-armer.entered
	owner.Go(func() { started <- apiPost(api.Handler(), "/api/runs", `{"agent":"`+nudgedAgent+`"}`).Code })
	select {
	case code := <-started:
		close(armer.release)
		if code >= 300 || <-reloaded != 200 {
			t.Fatalf("the run start gave %d while a reload armed its wakes", code)
		}
	case <-time.After(5 * time.Second):
		close(armer.release)
		t.Fatal("a run start waited on a slow arm after a reload")
	}
	cancel()
	owner.Wait()
	e.Wait()
	logged := g.logs.String()
	if !strings.Contains(logged, "wake not armed") || !strings.Contains(logged, "schedule hourly UTC") ||
		!strings.Contains(logged, wakes.RouteName(hourlyOf(nudgedAgent))) {
		t.Errorf("the failed reload arm was not logged: %s", logged)
	}
}

func TestAC84AnUnreadableEntriesFileFailsGuardWakeAndCancelsNothing(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(scheduleRoute(nudgedAgent)))
	if err := g.served(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(".baori/entries.json"); err != nil {
		t.Fatal(err)
	}
	outcome, err := g.wake(g.routeWake(nudgedAgent, slotAt(10)), slotAt(10))
	if outcome != wakes.OutcomeFailed || err == nil || !strings.Contains(err.Error(), "not cancelled") {
		t.Fatalf("a wake with no entries file gave %s and %v", outcome, err)
	}
	if cancels := g.recorder.Of(wakestest.VerbCancel); len(cancels) != 0 || len(g.runsOf(nudgedAgent)) != 0 {
		t.Errorf("a wake with no entries file cancelled %+v and started %v", cancels, g.runsOf(nudgedAgent))
	}
}

func TestAC105EventBridgeWakesAreRefusedOnTheMemoryAndEmbeddedStores(t *testing.T) {
	inProject(t, "storage/\n")
	cases := map[string]serveOptions{
		"memory":   {Store: storeMemory, StoreConfig: storeChoice, Wakes: wakesEventBridge},
		"embedded": {Store: embedded.DefaultPath, StoreConfig: storeChoice, Wakes: wakesEventBridge},
	}
	for name, options := range cases {
		recorder := &wakestest.Recorder{}
		s := serving{options: options, logger: discard(), wakes: recorder, env: func(string) string { return "" }}
		err := serve(context.Background(), listen(t), s)
		if err == nil || !strings.Contains(err.Error(), "guard serve: --wakes eventbridge needs the Postgres store") ||
			!strings.Contains(err.Error(), "config/store.ts") {
			t.Errorf("serve on the %s store gave %v", name, err)
		}
		outcome, err := handleWake(context.Background(), s, wakes.Wake{Kind: wakes.KindSweep, Name: wakes.DailyName})
		if outcome != wakes.OutcomeFailed || err == nil || !strings.Contains(err.Error(), "guard wake: --wakes") {
			t.Errorf("guard wake on the %s store gave %s and %v", name, outcome, err)
		}
		if _, statErr := os.Stat(embedded.DefaultPath); statErr == nil || len(recorder.Calls()) != 0 {
			t.Errorf("on the %s store the store was opened or %+v armed", name, recorder.Calls())
		}
	}
}

func TestAC105EventBridgeWakesPassThePostgresStoreChoiceAndNameABrokenOne(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, connectionsFile, postgresConnections)
	options := serveOptions{
		Store: embedded.DefaultPath, StoreConfig: storeChoice, Connections: connectionsFile,
		Wakes: wakesEventBridge,
	}
	s := serving{options: options, logger: discard(), wakes: &wakestest.Recorder{}, env: func(string) string { return "" }}
	cases := map[string]string{postgresChoice: "reads its url from the environment", `{"store":9}`: "not a store config"}
	for choice, want := range cases {
		writeFile(t, storeChoice, choice)
		err := serve(context.Background(), listen(t), s)
		_, wakeErr := handleWake(context.Background(), s, wakes.Wake{Kind: wakes.KindSweep, Name: wakes.DailyName})
		for _, got := range []error{err, wakeErr} {
			if got == nil || !strings.Contains(got.Error(), want) || strings.Contains(got.Error(), "needs the Postgres") {
				t.Errorf("the store choice %s gave %v, want %s", choice, got, want)
			}
		}
	}
}
