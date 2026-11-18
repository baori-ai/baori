package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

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
		"memory":   {store: storeMemory, storeConfig: storeChoice, wakes: wakesEventBridge},
		"embedded": {store: embedded.DefaultPath, storeConfig: storeChoice, wakes: wakesEventBridge},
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
