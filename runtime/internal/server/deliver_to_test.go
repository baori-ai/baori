package server_test

import (
	"context"
	"crypto/x509"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/connections"
	outbound "github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

const (
	hookSecretName  = "ORDERS_HOOK_SECRET" //nolint:gosec // the name of a secret, not its value
	hookSecretValue = "whsec-synthetic-test-value-42"
	ordersAddress   = "orders"
	declaredHook    = "https://hooks.shop.example/in"
)

// deliveringSite is the routed refund guard whose entries also declare the delivery address orders at the url given.
func deliveringSite(t *testing.T, hook string) (*site, *entries.Source) {
	t.Helper()
	folder := t.TempDir()
	text := strings.TrimSuffix(routedRefund, "}") +
		`,"deliveries":{"orders":{"url":"` + hook + `","secret":"` + hookSecretName + `"}}}`
	path := filepath.Join(folder, "entries.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource(path)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	keyPath, made := keysFile(t, folder)
	s := newSiteWith(t, func(options *server.Options) {
		options.Entries = source
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
	})
	s.keys = made
	return s, source
}

// pick sends a request with a key and each Baori-Deliver-To value given, none when values is nil.
func (s *site) pick(method, path, key, body string, values []string) answer {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", "Bearer "+key)
	for _, value := range values {
		req.Header.Add(server.DeliverToHeader, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(resp)
	data, _ := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}

// @obligation AC-19
func TestAC19ABadBaoriDeliverToIs400BeforeAnyRunAndNamesNoAddress(t *testing.T) {
	s, _ := deliveringSite(t, declaredHook)
	routes := map[string]string{"/support/refunds": ticketInput(), runsPath: ticketBody()}
	for path, body := range routes {
		refusesEveryBadPick(t, s, path, body)
	}
	if runs, err := s.store.Runs(""); err != nil || len(runs) != 0 {
		t.Errorf("refused calls left %d runs, %v, want none", len(runs), err)
	}
	got := s.pick(http.MethodPost, "/support/refunds", s.keys.desk, ticketInput(), []string{ordersAddress})
	if got.status != http.StatusAccepted {
		t.Fatalf("a declared name got %d %s, want 202", got.status, got.body)
	}
	s.engine.Wait()
	run, _, err := s.store.LoadRun(field(t, got.body, "runId"))
	if err != nil || run.Delivery == nil || run.Delivery.Address != ordersAddress ||
		run.Delivery.ID != store.DeliveryID(run.ID, ordersAddress) {
		t.Errorf("the run holds %+v, %v, want the orders delivery with its stable id", run.Delivery, err)
	}
}

// refusesEveryBadPick checks each bad Baori-Deliver-To on one route is 400 naming no address, and that the key is
// checked before the header.
func refusesEveryBadPick(t *testing.T, s *site, path, body string) {
	t.Helper()
	bad := [][]string{{"billing"}, {""}, {declaredHook}, {ordersAddress, ordersAddress}, {"Orders"}}
	for _, values := range bad {
		got := s.pick(http.MethodPost, path, s.keys.desk, body, values)
		if got.status != http.StatusBadRequest || got.body == "" || strings.Contains(got.body, ordersAddress) ||
			strings.Contains(got.body, "hooks.shop.example") {
			t.Errorf("%s with %q: got %d %s, want 400 naming no address", path, values, got.status, got.body)
		}
	}
	got := s.pick(http.MethodPost, path, "not-a-key", body, []string{"billing"})
	if got.status != http.StatusUnauthorized {
		t.Errorf("%s: a wrong key with a bad header got %d, want the key checked first", path, got.status)
	}
}

// @obligation AC-25
func TestAC25NoHeaderAScheduledRunOrAnMCPCallDeliversNowhereAndTheRunReadsAsToday(t *testing.T) {
	s, _ := deliveringSite(t, declaredHook)
	got := s.pick(http.MethodPost, "/support/refunds", s.keys.desk, ticketInput(), nil)
	if got.status != http.StatusAccepted {
		t.Fatalf("got %d %s, want 202", got.status, got.body)
	}
	s.files["waiting.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"waiting","version":"1.0.0","steps":[` +
		`{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}]}`)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	route := entries.Route{
		Kind: entries.KindSchedule, Agent: waitingAgent, Address: "every night",
	}
	if err := s.server.Scheduled().StartScheduled(route); err != nil {
		t.Fatal(err)
	}
	s.engine.Wait()
	runs, err := s.store.Runs("")
	if err != nil || len(runs) != 2 {
		t.Fatalf("got %d runs, %v", len(runs), err)
	}
	for _, run := range runs {
		if run.Delivery != nil {
			t.Errorf("the run %s from %s holds a delivery %+v", run.ID, run.Entry, run.Delivery)
		}
	}
	read := s.pick(http.MethodGet, "/api/runs/"+field(t, got.body, "runId"), s.keys.desk, "", nil)
	if read.status != http.StatusOK || strings.Contains(read.body, `"delivery"`) {
		t.Errorf("GET /api/runs/<id> gave %d %s, want the run as today with no delivery", read.status, read.body)
	}
}

// @obligation AC-23
func TestAC23AfterSixFailuresTheRunShowsDeliveryFailedInPlainWordsAndLeaksNothing(t *testing.T) {
	const receiverText = "receiver-stack-trace-detail"
	hook := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(receiverText))
	}))
	t.Cleanup(hook.Close)
	parsed, _ := url.Parse(hook.URL)
	s, source := deliveringSite(t, "https://example.com:"+parsed.Port()+"/in")
	got := s.pick(http.MethodPost, "/support/refunds", s.keys.desk, ticketInput(), []string{ordersAddress})
	s.engine.Wait()
	runID := field(t, got.body, "runId")
	logs := &strings.Builder{}
	wired := deliveriesOf(s, source, hook, logs)
	ended, _, _ := s.store.LoadRun(runID)
	ended.Status, ended.Result = store.RunCompleted, map[string]any{"refunded": true}
	if err := wired.Store.UpdateRun(ended); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= outbound.MaxAttempts; attempt++ {
		name := wakes.DeliveryWake(runID, attempt, ended.Created).Name
		if err := wired.Keyed[wakes.DeliverPrefix](context.Background(), name); err != nil {
			t.Fatal(err)
		}
	}
	read := s.pick(http.MethodGet, "/api/runs/"+runID, s.keys.desk, "", nil)
	if !strings.Contains(read.body, `"state":"failed"`) || !strings.Contains(read.body, `\"orders\"`) ||
		!strings.Contains(read.body, "status 502") {
		t.Fatalf("GET /api/runs/<id> gave %s, want delivery failed naming orders and status 502", read.body)
	}
	for _, leak := range []string{hookSecretValue, mountHost, receiverText, "example.com:" + parsed.Port()} {
		if strings.Contains(read.body, leak) || strings.Contains(logs.String(), leak) {
			t.Errorf("the answer or the guard log holds %q", leak)
		}
	}
}

// deliveriesOf is deliveries over the site's store, reading the site's entries and trusting the hook's certificate.
func deliveriesOf(s *site, source *entries.Source, hook *httptest.Server, logs *strings.Builder) outbound.Wired {
	roots := x509.NewCertPool()
	roots.AddCert(hook.Certificate())
	return outbound.New(outbound.Options{
		Store: s.store, Scheduler: &wakestest.Recorder{},
		Table:   func() (*entries.Table, error) { return source.Table(), nil },
		Secrets: func(name string) (string, bool) { return hookSecretValue, name == hookSecretName },
		Fence:   connections.OpenLoopbackForTests(connections.Fence{Resolver: fixedResolver{}, Roots: roots}),
		Logger:  slog.New(slog.NewTextHandler(logs, nil)),
	})
}

// fixedResolver answers every name with 127.0.0.1, where the test receiver listens.
type fixedResolver struct{}

func (fixedResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr(mountHost)}, nil
}

// pickOnce sends a keyed request with an Idempotency-Key and one Baori-Deliver-To address, or none when empty.
func (s *site) pickOnce(key, body, address string) answer {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+"/support/refunds",
		strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", "Bearer "+s.keys.desk)
	req.Header.Set(door.IdempotencyKey, key)
	if address != "" {
		req.Header.Set(server.DeliverToHeader, address)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(resp)
	data, _ := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}

// @obligation AC-1003
func TestAC1003TheSameIdempotencyKeyAndBodyToAnotherDeliveryAddressIs422(t *testing.T) {
	s, source := deliveringSite(t, declaredHook)
	table := *source.Table()
	table.Deliveries = maps.Clone(table.Deliveries)
	table.Deliveries["erp"] = table.Deliveries[ordersAddress]
	source.Set(&table)
	first := s.pickOnce("b204t-1", ticketInput(), ordersAddress)
	runID := field(t, first.body, "runId")
	if first.status != http.StatusAccepted || runID == "" {
		t.Fatalf("the first call gave %d %s", first.status, first.body)
	}
	same := s.pickOnce("b204t-1", ticketInput(), ordersAddress)
	if same.status != http.StatusAccepted || field(t, same.body, "runId") != runID ||
		same.header.Get(door.Replayed) != trueText {
		t.Fatalf("the same call to the same address gave %d %s %v, want a replay", same.status, same.body, same.header)
	}
	for name, address := range map[string]string{"another address": "erp", "no address": ""} {
		got := s.pickOnce("b204t-1", ticketInput(), address)
		if got.status != http.StatusUnprocessableEntity || got.body != sentenceOf(door.OtherRequest) {
			t.Errorf("the same key and body to %s gave %d %s, want 422", name, got.status, got.body)
		}
	}
	oneRunTo(t, s, runID, ordersAddress)
}

// oneRunTo checks the site holds one run, the one given, delivering to the address given.
func oneRunTo(t *testing.T, s *site, runID, address string) {
	t.Helper()
	s.engine.Wait()
	run, _, err := s.store.LoadRun(runID)
	if runs, _ := s.store.Runs(""); err != nil || len(runs) != 1 || run.Delivery == nil ||
		run.Delivery.Address != address {
		t.Fatalf("got %d runs, the first delivering to %+v (%v), want one run to %s", len(runs), run.Delivery, err,
			address)
	}
}
