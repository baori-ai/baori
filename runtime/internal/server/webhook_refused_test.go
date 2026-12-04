package server_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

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
