package server_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	molliePath    = "/webhooks/mollie-payments"
	wooPath       = "/webhooks/woocommerce"
	wooValue      = "fake-woocommerce-webhook-value"
	mollieScope   = "webhook:mollie-payments\x00mollie"
	triggerRoutes = `{"entries":1,"routes":[` +
		`{"kind":"webhook","source":"mollie-payments","address":"/webhooks/mollie-payments","agent":"payments",` +
		`"file":"entries/agents.ts","auth":{"kind":"signature","connection":"mollie"},"public":false,` +
		`"signing":{"scheme":"hint","connection":"mollie","tolerance":300,"fetch":"get-payment",` +
		`"state":["status","amountRefunded.value"],"deliveryId":{"field":"id"}}},` +
		`{"kind":"webhook","source":"woocommerce","address":"/webhooks/woocommerce","agent":"orders",` +
		`"file":"entries/agents.ts","auth":{"kind":"signature","connection":"woocommerce"},"public":false,` +
		`"signing":{"scheme":"hmac-sha256","connection":"woocommerce","secret":"WOOCOMMERCE_WEBHOOK_SECRET",` +
		`"tolerance":300,"deliveryId":{"field":"id","header":"X-WC-Webhook-Topic","with":"date_modified_gmt"},` +
		`"signatureHeader":"X-WC-Webhook-Signature","encoding":"base64","algorithm":"sha256","timestamp":false}}]}`
)

// mollieAPI is the Mollie a trigger test plays: the status of each payment it knows, the reads it answered, and
// whether it is down.
type mollieAPI struct {
	mu     sync.Mutex
	status map[string]string
	reads  int
	down   bool
}

func (m *mollieAPI) fetch(_ context.Context, _ entries.Route, input any) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	fields, _ := input.(map[string]any)
	id, _ := fields["id"].(string)
	status, known := m.status[id]
	if m.down || !known {
		return nil, errors.New("mollie did not answer")
	}
	return map[string]any{"id": id, "status": status, "amountRefunded": map[string]any{"value": "0.00"}}, nil
}

func (m *mollieAPI) set(id, status string, down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status[id], m.down = status, down
}

type triggerSite struct {
	*hookSite
	mollie *mollieAPI
}

func newTriggerSite(t *testing.T) *triggerSite {
	t.Helper()
	table, err := entries.Parse([]byte(triggerRoutes))
	if err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource("")
	source.Set(table)
	site := &triggerSite{hookSite: &hookSite{
		clock: &pinnedClock{at: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)}, log: &bytes.Buffer{},
		env: map[string]string{"WOOCOMMERCE_WEBHOOK_SECRET": wooValue},
	}, mollie: &mollieAPI{status: map[string]string{}}}
	var mu sync.Mutex
	site.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock = source, site.clock
		options.Logger = slog.New(slog.NewTextHandler(lockedWriter{mu: &mu, w: site.log}, nil))
		options.Env = func(key string) string { return site.env[key] }
		options.Door = &door.Door{Keys: keys.NewStore(""), Limiter: door.NewLimiter(), Fetch: site.mollie.fetch}
		options.Plans = server.NewPlans(fstest.MapFS{
			"payments.json": {Data: eventPlan("payments", "")}, "orders.json": {Data: eventPlan("orders", "")},
		}, options.Engine.Check)
		if err := options.Plans.Reload(); err != nil {
			t.Fatal(err)
		}
	})
	return site
}

func (s *triggerSite) notice(id string) answer {
	s.t.Helper()
	return s.post(molliePath, `{"id":"`+id+`"}`, nil)
}

func (s *triggerSite) order(body, topic string) answer {
	s.t.Helper()
	mac := hmac.New(sha256.New, []byte(wooValue))
	mac.Write([]byte(body))
	return s.post(wooPath, body, map[string]string{
		"X-WC-Webhook-Signature": base64.StdEncoding.EncodeToString(mac.Sum(nil)), "X-WC-Webhook-Topic": topic,
		"X-WC-Webhook-Delivery-ID": "0f5c2b9a1d7e4c3b8a6f2e1d0c9b8a7f",
	})
}

func (s *triggerSite) counts() (int, int) {
	s.t.Helper()
	records, _ := repeatsIn(s.store)
	return s.runCount(), records
}

func TestTD01M7MF8XB2AC9ForgedHintConsumesNoRepeatRecord(t *testing.T) {
	s := newTriggerSite(t)
	s.mollie.set("tr_1", "open", false)
	if got := s.notice("tr_1"); got.status != http.StatusAccepted {
		t.Fatalf("the first notice gave %d %s", got.status, got.body)
	}
	forged := s.notice("tr_1")
	if runs, records := s.counts(); runs != 1 || records != 1 || forged.header.Get(door.Replayed) != trueText {
		t.Fatalf("a forged notice whose read shows no change left %d runs and %d records", runs, records)
	}
	s.mollie.set("tr_1", "paid", false)
	if got := s.notice("tr_1"); got.status != http.StatusAccepted || got.header.Get(door.Replayed) != "" {
		t.Fatalf("the genuine paid notice gave %d %s, want a new run", got.status, got.body)
	}
	if runs, _ := s.counts(); runs != 2 {
		t.Fatalf("the genuine paid notice left %d runs, want exactly one more", runs)
	}
	early := newTriggerSite(t)
	early.mollie.set("tr_2", "open", false)
	early.notice("tr_2")
	early.mollie.set("tr_2", "paid", false)
	if got := early.notice("tr_2"); got.status != http.StatusAccepted || got.header.Get(door.Replayed) != "" {
		t.Fatalf("a forged notice sent first used up the genuine paid notice: %d %s", got.status, got.body)
	}
}

func TestTD01M7MF8XB2AC10AHintWhoseFetchFailsKeepsNothingAndIsRetryable(t *testing.T) {
	s := newTriggerSite(t)
	s.mollie.set("tr_1", "paid", true)
	got := s.notice("tr_1")
	if runs, records := s.counts(); got.status != http.StatusServiceUnavailable || runs != 0 || records != 0 {
		t.Fatalf("a notice whose read failed gave %d with %d runs and %d records", got.status, runs, records)
	}
	s.mollie.set("tr_1", "paid", false)
	if again := s.notice("tr_1"); again.status != http.StatusAccepted || s.runCount() != 1 {
		t.Fatalf("the resend after the read failed gave %d %s", again.status, again.body)
	}
}

func TestTD01M7MF8XB2AC11ABurstOfHintNoticesOverTheConnectionRateIsRefusedBeforeAnyFetch(t *testing.T) {
	s := newTriggerSite(t)
	s.mollie.set("tr_1", "paid", false)
	for range door.HintPerMinute {
		s.notice("tr_1")
	}
	over := s.notice("tr_1")
	if over.status != http.StatusTooManyRequests || s.mollie.reads != door.HintPerMinute {
		t.Fatalf("a notice over the rate gave %d after %d reads, want 429 before any read", over.status, s.mollie.reads)
	}
}

func TestTD01M7MF8XB2AC12ConcurrentDeliveriesWithOneRepeatKeyStartOneRun(t *testing.T) {
	s := newTriggerSite(t)
	s.mollie.set("tr_1", "paid", false)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if got := s.notice("tr_1"); got.status != http.StatusAccepted && got.status != http.StatusConflict {
				t.Errorf("a concurrent notice gave %d %s", got.status, got.body)
			}
		})
	}
	group.Wait()
	if runs, records := s.counts(); runs != 1 || records != 1 {
		t.Fatalf("eight concurrent notices started %d runs and kept %d records, want one", runs, records)
	}
}

func TestTD01M7MF8XB2AC13AResendAfterTheKeyFormatChangeStartsOneRunUnderTheNewKey(t *testing.T) {
	s := newTriggerSite(t)
	old := store.Repeat{
		Scope: mollieScope, Key: "tr_1", Digest: door.Digest([]byte(`{"id":"tr_1"}`)), RunID: "run_before_upgrade",
		Expires: s.clock.Now().Add(door.RepeatWindow),
	}
	if err := s.store.SaveRepeat(old); err != nil {
		t.Fatal(err)
	}
	s.mollie.set("tr_1", "paid", false)
	first := s.notice("tr_1")
	again := s.notice("tr_1")
	if first.status != http.StatusAccepted || first.header.Get(door.Replayed) != "" ||
		again.header.Get(door.Replayed) != trueText || s.runCount() != 1 {
		t.Fatalf("a resend after the upgrade gave %d then %d with %d runs", first.status, again.status, s.runCount())
	}
	if held, found, _ := s.store.Repeat(mollieScope, "tr_1", s.clock.Now()); !found || held.RunID != old.RunID {
		t.Fatalf("the record of the old format was not left to expire: %+v", held)
	}
}

func TestTD01M7MG1TA2AC15WoocommerceSameSecondOrdersStartTwoRuns(t *testing.T) {
	s := newTriggerSite(t)
	first := `{"id":727,"status":"processing","date_modified_gmt":"2026-11-17T09:00:00"}`
	second := `{"id":728,"status":"processing","date_modified_gmt":"2026-11-17T09:00:00"}`
	for _, body := range []string{first, second} {
		if got := s.order(body, "order.created"); got.status != http.StatusAccepted {
			t.Fatalf("an order in the same second gave %d %s", got.status, got.body)
		}
	}
	resend := s.order(second, "order.created")
	if runs, _ := s.counts(); runs != 2 || resend.header.Get(door.Replayed) != trueText {
		t.Fatalf("two orders and a byte-identical resend started %d runs, want two", runs)
	}
}
