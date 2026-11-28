package deliverywire_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/deliverywire"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// declared is a table with one delivery address, hooks, whose secret is HOOKS_SECRET.
func declared() *entries.Table {
	return &entries.Table{Deliveries: map[string]entries.Delivery{
		"hooks": {URL: "https://hooks.example.test/baori", Secret: "HOOKS_SECRET"},
	}}
}

func inputs(table *entries.Table, secret string, scheduler wakes.Scheduler, logs *bytes.Buffer) deliverywire.Inputs {
	return deliverywire.Inputs{
		Store: memory.New(), Scheduler: scheduler,
		Table:  func() (*entries.Table, error) { return table, nil },
		Secret: func(string) string { return secret }, Now: time.Now,
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
	}
}

func TestAC20WithASchedulerTheEngineStoreIsTheOutboxAndTheDeliverHandlerIsKeyed(t *testing.T) {
	var logs bytes.Buffer
	in := inputs(declared(), "synthetic", &wakestest.Recorder{}, &logs)
	wired, err := deliverywire.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, outbox := wired.Store.(*delivery.Outbox); !outbox || wired.Keyed[wakes.DeliverPrefix] == nil {
		t.Fatalf("wired %T with keyed %v", wired.Store, wired.Keyed)
	}
	if keyed := deliverywire.Keyed(in); keyed[wakes.DeliverPrefix] == nil || logs.Len() != 0 {
		t.Errorf("keyed %v, log %s", keyed, logs.String())
	}
}

func TestAC25WithNoSchedulerTheStoreIsLeftAsItIsAndOneLineSaysNothingIsDelivered(t *testing.T) {
	var logs bytes.Buffer
	in := inputs(declared(), "synthetic", nil, &logs)
	wired, err := deliverywire.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, outbox := wired.Store.(*delivery.Outbox); outbox || wired.Keyed != nil || deliverywire.Keyed(in) != nil {
		t.Fatalf("wired %T with keyed %v", wired.Store, wired.Keyed)
	}
	if strings.Count(logs.String(), "no run output is delivered") != 1 {
		t.Errorf("the log is %s", logs.String())
	}
	logs.Reset()
	if _, err := deliverywire.Build(inputs(&entries.Table{}, "", nil, &logs)); err != nil || logs.Len() != 0 {
		t.Errorf("no declarations gave %v and log %s", err, logs.String())
	}
}

func TestAC25AnUnsetSecretRefusesTheStartNamingItAndKeepsTheStore(t *testing.T) {
	var logs bytes.Buffer
	in := inputs(declared(), "", &wakestest.Recorder{}, &logs)
	wired, err := deliverywire.Build(in)
	if err == nil || !strings.Contains(err.Error(), "HOOKS_SECRET") || wired.Store != in.Store {
		t.Fatalf("got %v with store %T", err, wired.Store)
	}
}
