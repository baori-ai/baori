package wakes_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const seamRun = "run_0123456789abcdef0123456789"

type keyedSweeper struct{ swept int }

func (s *keyedSweeper) ExpireDue() error {
	s.swept++
	return nil
}

func keyedHandler(sweep wakes.Sweeper, keyed map[string]func(context.Context, string) error) wakes.Handler {
	return wakes.Handler{Sweep: sweep, Logger: slog.New(slog.DiscardHandler), Keyed: keyed}
}

func TestAC1AKeyedSweepWakeRunsItsHandlerByNameAndNothingElse(t *testing.T) {
	sweep := &keyedSweeper{}
	var got []string
	keyed := map[string]func(context.Context, string) error{
		wakes.DeliverPrefix: func(_ context.Context, name string) error {
			got = append(got, "deliver "+name)
			return nil
		},
		"deliver-run_x": func(_ context.Context, name string) error {
			got = append(got, "longer "+name)
			return nil
		},
	}
	h := keyedHandler(sweep, keyed)
	wake := wakes.DeliveryWake(seamRun, 2, time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	outcome, err := h.Handle(context.Background(), wake)
	if err != nil || outcome != wakes.OutcomeSwept {
		t.Fatalf("outcome, err = %s, %v", outcome, err)
	}
	if _, err := h.Handle(context.Background(), wakes.Wake{Kind: wakes.KindSweep, Name: "deliver-run_x-1"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"deliver deliver-" + seamRun + "-2", "longer deliver-run_x-1"}
	if strings.Join(got, ",") != strings.Join(want, ",") || sweep.swept != 0 {
		t.Fatalf("got %v and %d sweeps, want %v and none", got, sweep.swept, want)
	}
	if _, err := h.Handle(context.Background(), wakes.ForPark(seamRun, time.Now())); err != nil || sweep.swept != 1 {
		t.Fatalf("a wake with no keyed prefix did not settle the store: %v, %d", err, sweep.swept)
	}
}

func TestAC1AKeyedHandlerThatFailsFailsTheWakeAndNoKeyedMapSweepsAsBefore(t *testing.T) {
	broken := errors.New("broken send")
	h := keyedHandler(&keyedSweeper{}, map[string]func(context.Context, string) error{
		wakes.DeliverPrefix: func(context.Context, string) error { return broken },
	})
	outcome, err := h.Handle(context.Background(), wakes.DeliveryWake(seamRun, 1, time.Now()))
	if outcome != wakes.OutcomeFailed || !errors.Is(err, broken) {
		t.Fatalf("outcome, err = %s, %v", outcome, err)
	}
	sweep := &keyedSweeper{}
	plain := keyedHandler(sweep, nil)
	if _, err := plain.Handle(context.Background(), wakes.DeliveryWake(seamRun, 1, time.Now())); err != nil {
		t.Fatal(err)
	}
	if sweep.swept != 1 {
		t.Fatalf("with no keyed handlers a delivery wake swept %d times, want once", sweep.swept)
	}
}

func TestAC1ADeliveryWakeIsNamedDeliverRunAttempt(t *testing.T) {
	at := time.Date(2026, 11, 28, 13, 0, 0, 0, time.FixedZone("CET", 3600))
	wake := wakes.DeliveryWake(seamRun, 6, at)
	want := wakes.Wake{Kind: wakes.KindSweep, Name: "deliver-" + seamRun + "-6", At: at.UTC()}
	if wake != want {
		t.Fatalf("wake = %+v, want %+v", wake, want)
	}
	payload, _ := json.Marshal(wakes.Payload{Kind: wake.Kind, Name: wake.Name, At: wake.At.Format(time.RFC3339)})
	if parsed, err := wakes.Parse(payload); err != nil || parsed.Name != wake.Name {
		t.Fatalf("the delivery wake does not parse back: %v", err)
	}
}

func TestAC1ADeliveryWakeNameReadsBackItsRunAndAttemptOnly(t *testing.T) {
	run, attempt, ok := wakes.DeliveryOf(wakes.DeliveryWake(seamRun, 6, time.Now()).Name)
	if !ok || run != seamRun || attempt != 6 {
		t.Fatalf("DeliveryOf = %s, %d, %v", run, attempt, ok)
	}
	for _, name := range []string{
		"continue-run_a-1", "deliver-", "deliver-run_a", "deliver-run_a-0", "deliver-run_a-x",
		"deliver--3", "deliver-run_a-+2",
	} {
		if _, _, ok := wakes.DeliveryOf(name); ok {
			t.Errorf("%s read as a delivery wake", name)
		}
	}
}

const seamDeliveries = `{"entries":1,"routes":[],"deliveries":{"billing":{"url":"https://hooks.example.com/in",` +
	`"secret":"BILLING_HOOK"}}}`

func TestAC1EntriesGiveADeclaredDeliveryByExactNameOnly(t *testing.T) {
	table, err := entries.Parse([]byte(seamDeliveries))
	if err != nil {
		t.Fatal(err)
	}
	found, ok := table.Delivery("billing")
	if want := (entries.Delivery{URL: "https://hooks.example.com/in", Secret: "BILLING_HOOK"}); !ok || found != want {
		t.Fatalf("Delivery(billing) = %+v, %v", found, ok)
	}
	for _, name := range []string{"Billing", "billing ", "ops", ""} {
		if _, ok := table.Delivery(name); ok {
			t.Errorf("%q was found", name)
		}
	}
}

func TestAC1EntriesWithNoDeliveriesFindNoneAndAnHTTPURLDoesNotParse(t *testing.T) {
	plain, err := entries.Parse([]byte(`{"entries":1,"routes":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.Delivery("billing"); ok || plain.Deliveries != nil {
		t.Fatal("a table with no deliveries declared found one")
	}
	if _, err := entries.Parse([]byte(strings.Replace(seamDeliveries, "https://", "http://", 1))); err == nil {
		t.Fatal("an http delivery url parsed")
	}
}

func TestAC1TheDeliveryIDIsStablePerRunAndAddress(t *testing.T) {
	if store.NewDelivery(seamRun, "") != nil {
		t.Fatal("a run with no address got a delivery")
	}
	made := store.NewDelivery(seamRun, "billing")
	same := made.ID == store.DeliveryID(seamRun, "billing") && strings.HasPrefix(made.ID, "dlv_")
	if !same || made.ID == store.DeliveryID(seamRun, "ops") || made.ID == store.DeliveryID("run_other", "billing") {
		t.Fatalf("delivery id %s is not stable per run and address", made.ID)
	}
}

func TestAC1TheRunCarriesItsDeliveryInItsJSONAndNoneWhenNotAsked(t *testing.T) {
	made := store.NewDelivery(seamRun, "billing")
	made.State, made.Attempts = store.DeliveryPending, 1
	data, err := json.Marshal(store.Run{ID: seamRun, Delivery: made})
	if err != nil {
		t.Fatal(err)
	}
	var back store.Run
	if err := json.Unmarshal(data, &back); err != nil || back.Delivery == nil || *back.Delivery != *made {
		t.Fatalf("the delivery did not round-trip: %s", data)
	}
	if plain, _ := json.Marshal(store.Run{ID: seamRun}); strings.Contains(string(plain), "delivery") {
		t.Fatalf("a run without a delivery names one: %s", plain)
	}
}

func get(t *testing.T, transport http.RoundTripper, address string) (string, error) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return "", err
	}
	defer func() { _ = answer.Body.Close() }()
	body, err := io.ReadAll(answer.Body)
	return string(body), err
}

func TestAC1TheFenceTransportIgnoresTheProxyAndRefusesLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "reached")
	}))
	t.Cleanup(server.Close)
	t.Setenv("HTTP_PROXY", "http://proxy.invalid:3128")
	t.Setenv("HTTPS_PROXY", "http://proxy.invalid:3128")
	open := connections.OpenLoopbackForTests(connections.Fence{}).Transport("billing")
	if open.Proxy != nil {
		t.Fatal("the fence transport reads a proxy")
	}
	if body, err := get(t, open, server.URL); err != nil || body != "reached" {
		t.Fatalf("the open fence did not reach the test server: %q, %v", body, err)
	}
	_, err := get(t, connections.Fence{}.Transport("billing"), server.URL)
	if !errors.Is(err, connections.ErrFenced) || !strings.Contains(err.Error(), "billing") {
		t.Fatalf("a loopback address was not fenced: %v", err)
	}
}
