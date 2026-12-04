package server_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	hookValue  = "fake-zendesk-signing-value"
	hookPath   = "/webhooks/zendesk"
	slackPath  = "/webhooks/slack"
	hookIDName = "X-Zendesk-Webhook-Invocation-Id"
	slackValue = "fake-slack-signing-value"
	otherValue = "fake-other-value"
)

const hookRoutes = `{"entries":1,"routes":[` +
	`{"kind":"http","address":"/support/refunds","agent":"refund","file":"entries/agents.ts",` +
	`"auth":{"kind":"api-key"},"public":false},` +
	`{"kind":"webhook","source":"slack","address":"/webhooks/slack","agent":"refund","file":"entries/agents.ts",` +
	`"auth":{"kind":"signature","connection":"chat"},"public":false,"signing":{"scheme":"slack","connection":"chat",` +
	`"secret":"SLACK_SIGNING_SECRET","tolerance":300,"deliveryId":{"field":"event_id"}}},` +
	`{"kind":"webhook","source":"zendesk","address":"/webhooks/zendesk","agent":"refund","file":"entries/agents.ts",` +
	`"auth":{"kind":"signature","connection":"zendesk"},"public":false,"rateLimit":{"count":2,"per":"min"},` +
	`"signing":{"scheme":"hmac-sha256","connection":"zendesk","secret":"ZENDESK_WEBHOOK_SECRET","tolerance":300,` +
	`"deliveryId":{"header":"X-Zendesk-Webhook-Invocation-Id"}}}]}`

// pinnedClock is a clock a test sets; the guard never sleeps on it.
type pinnedClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *pinnedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *pinnedClock) Sleep(context.Context, time.Duration) error { return nil }

func (c *pinnedClock) move(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(by)
}

// hookSite is a site routing a signed Zendesk-style and Slack-style webhook to refund, with a log a test reads.
type hookSite struct {
	*site
	clock *pinnedClock
	log   *bytes.Buffer
	env   map[string]string
}

func newHookSite(t *testing.T) *hookSite {
	t.Helper()
	path := filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(path, []byte(hookRoutes), 0o600); err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource(path)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	h := &hookSite{
		clock: &pinnedClock{at: time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)}, log: &bytes.Buffer{},
		env: map[string]string{"ZENDESK_WEBHOOK_SECRET": hookValue, signingEnv: slackValue},
	}
	var mu sync.Mutex
	h.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock = source, h.clock
		options.Logger = slog.New(slog.NewTextHandler(lockedWriter{mu: &mu, w: h.log}, nil))
		options.Env = func(key string) string { return h.env[key] }
	})
	return h
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func zendeskSignature(secret, stamp, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + body))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// delivery is one Zendesk-style delivery: its body, id and the time it says it was signed.
type delivery struct {
	body   string
	id     string
	secret string
	signed time.Time
}

func (h *hookSite) signed(body, id string) delivery {
	return delivery{body: body, id: id, secret: hookValue, signed: h.clock.Now()}
}

func (h *hookSite) send(d delivery) answer {
	h.t.Helper()
	stamp := d.signed.Format(time.RFC3339)
	return h.post(hookPath, d.body, map[string]string{
		signing.DefaultSignatureHeader: zendeskSignature(d.secret, stamp, d.body),
		signing.DefaultTimestampHeader: stamp, hookIDName: d.id,
	})
}

func (h *hookSite) post(path, body string, headers map[string]string) answer {
	h.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, h.url+path, strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer closeBody(resp)
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}

func (h *hookSite) runCount() int {
	h.t.Helper()
	h.engine.Wait()
	runs, err := h.store.Runs("")
	if err != nil {
		h.t.Fatal(err)
	}
	return len(runs)
}

func (h *hookSite) noRunNoRecordNoEvent(why string) {
	h.t.Helper()
	if got := h.runCount(); got != 0 {
		h.t.Errorf("%s: %d runs started", why, got)
	}
	if got, counted := repeatsIn(h.store); counted && got != 0 {
		h.t.Errorf("%s: %d repeat records written", why, got)
	}
}

// repeatsIn counts the repeat records of a store that can count them; the memory store can.
func repeatsIn(s store.Store) (int, bool) {
	counter, counts := s.(interface{ Repeats() int })
	if !counts {
		return 0, false
	}
	return counter.Repeats(), true
}

func sentenceOf(text string) string {
	return `{"error":"` + text + `"}` + "\n"
}

func TestAC9ASignedDeliveryRetriedAnswersTheSameRunMarkedReplayed(t *testing.T) {
	h := newHookSite(t)
	first := h.send(h.signed(ticketInput(), "inv-1"))
	runID := field(t, first.body, "runId")
	if first.status != http.StatusAccepted || runID == "" || first.header.Get(door.Replayed) != "" {
		t.Fatalf("got %d %s", first.status, first.body)
	}
	again := h.send(h.signed(ticketInput(), "inv-1"))
	if again.status != http.StatusAccepted || field(t, again.body, "runId") != runID ||
		again.header.Get(door.Replayed) != trueText {
		t.Fatalf("the retry got %d %s %v", again.status, again.body, again.header)
	}
	expect(t, "runs", h.runCount(), 1)
}

func TestAC30ASignedDeliveryStartsItsRunAsTheWebhookThroughItsRoute(t *testing.T) {
	h := newHookSite(t)
	runID := field(t, h.send(h.signed(ticketInput(), "inv-1")).body, "runId")
	run, _, err := h.store.LoadRun(runID)
	if err != nil {
		t.Fatalf("loading the run: %v", err)
	}
	want := events.Actor{Kind: events.ActorSystem, Name: "webhook:zendesk"}
	if run.Actor != want || run.Entry != "webhook "+hookPath {
		t.Errorf("got %+v through %q, want the webhook as starter", run.Actor, run.Entry)
	}
}

func TestAC10RetriesWhileTheApprovalHoldsAndAfterItGetTheSameRunAndOneApproval(t *testing.T) {
	h := newHookSite(t)
	runID := field(t, h.send(h.signed(ticketInput(), "inv-7")).body, "runId")
	h.engine.Wait()
	approval := h.pendingID()
	if got := field(t, h.send(h.signed(ticketInput(), "inv-7")).body, "runId"); got != runID {
		t.Fatalf("a retry while the approval holds got %s, want %s", got, runID)
	}
	h.do(http.MethodPost, "/api/approvals/"+approval, `{"decision":"approved","by":"sara","revision":1}`)
	h.engine.Wait()
	h.clock.move(time.Minute)
	if got := field(t, h.send(h.signed(ticketInput(), "inv-7")).body, "runId"); got != runID {
		t.Fatalf("a retry after the approval got %s, want %s", got, runID)
	}
	started, asked := 0, 0
	for _, event := range h.events(runID) {
		if event.Type == events.TypeRunStarted {
			started++
		}
		if event.Name == "approval.requested" {
			asked++
		}
	}
	if started != 1 || asked != 1 || h.runCount() != 1 {
		t.Errorf("got %d starts, %d approval requests and %d runs, want one of each", started, asked, h.runCount())
	}
}

func (h *hookSite) events(runID string) []events.Event {
	h.t.Helper()
	stored, err := h.store.Events(runID, 0)
	if err != nil {
		h.t.Fatal(err)
	}
	return stored
}
