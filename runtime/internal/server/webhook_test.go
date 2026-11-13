package server_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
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

func TestAC3AC31ARefusedDeliveryStartsNothingWritesNoEventAndLogsOnlyItsReason(t *testing.T) {
	h := newHookSite(t)
	tampered := h.signed(ticketInput(), "inv-1")
	tampered.secret = otherValue
	stale := h.signed(ticketInput(), "inv-2")
	stale.signed = stale.signed.Add(-signing.Tolerance - time.Second)
	for _, refused := range []delivery{tampered, stale} {
		got := h.send(refused)
		if got.status != http.StatusUnauthorized || got.body != sentenceOf(signing.Refused) {
			t.Errorf("got %d %s, want 401 with the one sentence", got.status, got.body)
		}
	}
	body := h.signed(ticketInput(), "inv-3")
	stamp := body.signed.Format(time.RFC3339)
	swapped := h.post(hookPath, ticketInput()+" ", map[string]string{
		signing.DefaultSignatureHeader: zendeskSignature(hookValue, stamp, ticketInput()),
		signing.DefaultTimestampHeader: stamp, hookIDName: "inv-3",
	})
	expect(t, "a tampered body", swapped.status, http.StatusUnauthorized)
	h.noRunNoRecordNoEvent("refused deliveries")
	logged := h.log.String()
	if !strings.Contains(logged, "source=zendesk") || !strings.Contains(logged, `reason="signature not verified"`) {
		t.Errorf("the log has no reason and source: %s", logged)
	}
	for _, kept := range []string{hookValue, otherValue, zendeskSignature(hookValue, stamp, ticketInput())} {
		if strings.Contains(logged, kept) {
			t.Errorf("the log holds a secret or a signature: %s", logged)
		}
	}
}

func TestAC4AMissingSignatureHeaderIsRefusedWithTheOneSentence(t *testing.T) {
	h := newHookSite(t)
	got := h.post(hookPath, ticketInput(), map[string]string{hookIDName: "inv-1"})
	if got.status != http.StatusUnauthorized || got.body != sentenceOf(signing.Refused) {
		t.Errorf("got %d %s", got.status, got.body)
	}
	h.noRunNoRecordNoEvent("an unsigned delivery")
}

func TestAC6AForgedDeliveryWithARealIDDoesNotStopTheRealOne(t *testing.T) {
	h := newHookSite(t)
	forged := h.signed(ticketInput(), "inv-real")
	forged.secret = "fake-forger-value"
	expect(t, "the forgery", h.send(forged).status, http.StatusUnauthorized)
	genuine := h.send(h.signed(ticketInput(), "inv-real"))
	if genuine.status != http.StatusAccepted || genuine.header.Get(door.Replayed) != "" {
		t.Errorf("the real delivery got %d %s %v", genuine.status, genuine.body, genuine.header)
	}
}

func TestAC13AC14ABodyThatFailsTheInputIs422NamingThePathOnlyAndNothingStarts(t *testing.T) {
	h := newHookSite(t)
	cases := map[string]string{
		"a missing field":   `{"id":"1","subject":"s","body":"b","orderId":"1042"}`,
		"a wrong type":      `{"id":"1","subject":"s","body":"b","orderId":"1042","customerId":["<script>hostile</script>"]}`,
		"an empty body":     ``,
		"content not JSON":  `<xml>hostile</xml>`,
		"an extra hostile":  `{"id":"1","subject":"s","body":"b","orderId":"1042","customerId":"c","x":"hostile"}`,
		"a non-object body": `"hostile"`,
	}
	for why, body := range cases {
		h.clock.move(30 * time.Second)
		got := h.send(h.signed(body, "inv-"+why))
		if got.status != http.StatusUnprocessableEntity || strings.Contains(got.body, "hostile") {
			t.Errorf("%s: got %d %s, want 422 without the value", why, got.status, got.body)
		}
	}
	h.clock.move(30 * time.Second)
	missing := h.send(h.signed(`{"id":"1","subject":"s","body":"b","orderId":"1042"}`, "inv-m"))
	if !strings.Contains(missing.body, "customerId") {
		t.Errorf("the 422 does not name the field: %s", missing.body)
	}
	h.clock.move(30 * time.Second)
	if got := h.send(h.signed(`<xml/>`, "inv-x")); got.body != sentenceOf(door.NotJSON) {
		t.Errorf("not JSON: got %s", got.body)
	}
	bad := h.signed(`{"id":"1"}`, "inv-bad")
	bad.secret = otherValue
	expect(t, "a bad body with a bad signature", h.send(bad).status, http.StatusUnauthorized)
	h.noRunNoRecordNoEvent("bodies the input refuses")
}

func TestAC16ASourceAtItsLimitIs429WithRetryAfterAndStartsNothing(t *testing.T) {
	h := newHookSite(t)
	for _, id := range []string{"inv-a", "inv-b"} {
		expect(t, "delivery "+id, h.send(h.signed(ticketInput(), id)).status, http.StatusAccepted)
	}
	runs := h.runCount()
	over := h.send(h.signed(ticketInput(), "inv-c"))
	if over.status != http.StatusTooManyRequests || over.header.Get("Retry-After") != "30" ||
		over.body != sentenceOf("Too many deliveries from this sender. Try again in 30 seconds.") {
		t.Fatalf("got %d %s %v", over.status, over.body, over.header)
	}
	if got, counted := repeatsIn(h.store); h.runCount() != runs || (counted && got != 2) {
		t.Errorf("a refused delivery started a run or kept a record")
	}
}

func TestFR14UnsignedTrafficCannotSpendASourcesTokens(t *testing.T) {
	h := newHookSite(t)
	for range 10 {
		h.post(hookPath, ticketInput(), map[string]string{hookIDName: "x"})
	}
	expect(t, "a signed delivery after a flood", h.send(h.signed(ticketInput(), "inv-1")).status, http.StatusAccepted)
}

func slackHeaders(body string, at time.Time) map[string]string {
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(slackValue))
	mac.Write([]byte("v0:" + stamp + ":" + body))
	return map[string]string{
		"X-Slack-Request-Timestamp": stamp, "X-Slack-Signature": "v0=" + hex.EncodeToString(mac.Sum(nil)),
	}
}

func TestAC20ASignedSlackChallengeIsAnsweredAndStartsNothing(t *testing.T) {
	h := newHookSite(t)
	body := `{"type":"url_verification","challenge":"fake-challenge"}`
	got := h.post(slackPath, body, slackHeaders(body, h.clock.Now()))
	if got.status != http.StatusOK || field(t, got.body, "challenge") != "fake-challenge" {
		t.Fatalf("got %d %s", got.status, got.body)
	}
	unsigned := h.post(slackPath, body, map[string]string{})
	expect(t, "an unsigned challenge", unsigned.status, http.StatusUnauthorized)
	h.noRunNoRecordNoEvent("a challenge")
}

func TestAC21ASignedDeliveryWithNoDeliveryIDIsRefused(t *testing.T) {
	h := newHookSite(t)
	got := h.send(h.signed(ticketInput(), ""))
	if got.status != http.StatusBadRequest || got.body != sentenceOf(door.NoDeliveryID) {
		t.Errorf("got %d %s", got.status, got.body)
	}
	body := `{"type":"event_callback","event":{}}`
	noField := h.post(slackPath, body, slackHeaders(body, h.clock.Now()))
	expect(t, "a slack event with no event_id", noField.body, sentenceOf(door.NoDeliveryID))
	h.noRunNoRecordNoEvent("no delivery id")
}

func TestAC22AnUnsetSigningSecretRefusesEveryDeliveryNamingTheKey(t *testing.T) {
	h := newHookSite(t)
	delete(h.env, "ZENDESK_WEBHOOK_SECRET")
	got := h.send(h.signed(ticketInput(), "inv-1"))
	if got.status != http.StatusServiceUnavailable || got.body != sentenceOf(door.Unset("ZENDESK_WEBHOOK_SECRET")) {
		t.Errorf("got %d %s", got.status, got.body)
	}
	h.noRunNoRecordNoEvent("an unset secret")
}

func TestAWebhookPathWithNoRouteIsNotFound(t *testing.T) {
	h := newHookSite(t)
	expect(t, "an unknown source", h.post("/webhooks/nobody", "{}", nil).status, http.StatusNotFound)
}

func TestNFR1AnOversizedDeliveryIsRefusedBeforeItIsHashed(t *testing.T) {
	h := newHookSite(t)
	got := h.send(h.signed(strings.Repeat("x", 1<<20+1), "inv-big"))
	expect(t, "an oversized body", got.status, http.StatusBadRequest)
	if strings.Contains(h.log.String(), "signature not verified") {
		t.Error("an oversized body reached the signature check")
	}
}

func (h *hookSite) keyed(body, key string) answer {
	return h.post("/support/refunds", body, map[string]string{
		"Authorization": "Bearer " + keys.DevKey, door.IdempotencyKey: key,
	})
}

func TestAC7AC9FiftyParallelPostsWithOneIdempotencyKeyGetOneRun(t *testing.T) {
	h := newHookSite(t)
	var group sync.WaitGroup
	ids := make([]string, 50)
	for i := range 50 {
		group.Go(func() { ids[i] = field(t, h.keyed(ticketInput(), "order-1042").body, "runId") })
	}
	group.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("got run ids %v, want one", ids)
		}
	}
	if h.runCount() != 1 {
		t.Errorf("%d runs started, want 1", h.runCount())
	}
	if got := h.keyed(ticketInput(), "order-1042"); got.header.Get(door.Replayed) != trueText {
		t.Errorf("a replay was not marked: %v", got.header)
	}
	h.clock.move(door.RepeatWindow)
	if got := field(t, h.keyed(ticketInput(), "order-1042").body, "runId"); got == ids[0] {
		t.Error("a key after the window answered the old run")
	}
}

func TestAC12AnIdempotencyKeyWithADifferentBodyIs422(t *testing.T) {
	h := newHookSite(t)
	expect(t, "the first call", h.keyed(ticketInput(), "k-1").status, http.StatusAccepted)
	other := strings.Replace(ticketInput(), `"subject":"s"`, `"subject":"t"`, 1)
	got := h.keyed(other, "k-1")
	if got.status != http.StatusUnprocessableEntity || got.body != sentenceOf(door.OtherRequest) {
		t.Errorf("got %d %s", got.status, got.body)
	}
	changed := h.send(h.signed(ticketInput(), "inv-1"))
	expect(t, "the first delivery", changed.status, http.StatusAccepted)
	h.clock.move(time.Second)
	again := h.send(h.signed(other, "inv-1"))
	expect(t, "a delivery id with another body", again.body, sentenceOf(door.OtherDelivery))
}

func TestAC29FR39HTTPInputThatFailsIsStill400AndNoKeyBehavesAsBefore(t *testing.T) {
	h := newHookSite(t)
	got := h.keyed(`{"id":"1"}`, "")
	expect(t, "a bad http input", got.status, http.StatusBadRequest)
	first, second := h.keyed(ticketInput(), ""), h.keyed(ticketInput(), "")
	if field(t, first.body, "runId") == field(t, second.body, "runId") || second.header.Get(door.Replayed) != "" {
		t.Error("two calls with no key were treated as a repeat")
	}
}

func TestINV6OneIdempotencyKeyFromTwoCallersStartsTwoRuns(t *testing.T) {
	s, _, _ := routedSite(t)
	post := func(key string) string {
		got := s.fetchKeyed("/support/refunds", key, ticketInput(), "shared-key")
		return field(t, got.body, "runId")
	}
	desk, refundOnly := post(s.keys.desk), post(s.keys.refundOnly)
	if desk == "" || desk == refundOnly {
		t.Errorf("got %q and %q, want two runs", desk, refundOnly)
	}
	if again := post(s.keys.desk); again != desk {
		t.Errorf("the first caller's repeat got %q, want %q", again, desk)
	}
}

func (s *site) fetchKeyed(path, bearer, body, idempotency string) answer {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set(door.IdempotencyKey, idempotency)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(resp)
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}
