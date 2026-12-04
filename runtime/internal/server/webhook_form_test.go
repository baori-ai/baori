package server_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"encoding/base64"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	formType        = "application/x-www-form-urlencoded"
	twilioHookPath  = "/webhooks/twilio-texts"
	twilioHookEnv   = "TWILIO_AUTH_TOKEN"
	twilioHookToken = "fake-twilio-auth-token" //nolint:gosec // a made-up token for the test, not a credential
	twilioPublicURL = "https://guard.example.com"
	twilioTokenHead = "I-Twilio-Idempotency-Token" //nolint:gosec // the name of a header, not a credential
	formRoutes      = `{"entries":1,"routes":[` +
		`{"kind":"webhook","source":"mollie-payments","address":"/webhooks/mollie-payments","agent":"payments",` +
		`"file":"entries/agents.ts","auth":{"kind":"signature","connection":"mollie"},"public":false,` +
		`"signing":{"scheme":"hint","connection":"mollie","tolerance":300,"fetch":"get-payment",` +
		`"deliveryId":{"field":"id"}}},` +
		`{"kind":"webhook","source":"twilio-texts","address":"` + twilioHookPath + `","agent":"texts",` +
		`"file":"entries/agents.ts","auth":{"kind":"signature","connection":"twilio"},"public":false,` +
		`"signing":{"scheme":"twilio","connection":"twilio","secret":"` + twilioHookEnv + `","tolerance":300,` +
		`"deliveryId":{"header":"` + twilioTokenHead + `"}}}]}`
)

// newFormSite is a guard routing a Mollie classic notice and a Twilio text webhook, both sent as forms, through the
// full server wiring: the request checks in protect.go, then the webhook door.
func newFormSite(t *testing.T) *triggerSite {
	t.Helper()
	table, err := entries.Parse([]byte(formRoutes))
	if err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource("")
	source.Set(table)
	site := &triggerSite{hookSite: &hookSite{
		clock: &pinnedClock{at: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)}, log: &bytes.Buffer{},
		env: map[string]string{twilioHookEnv: twilioHookToken},
	}, mollie: &mollieAPI{status: map[string]string{}}}
	var mu sync.Mutex
	site.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock = source, site.clock
		options.Logger = slog.New(slog.NewTextHandler(lockedWriter{mu: &mu, w: site.log}, nil))
		options.Env = func(key string) string { return site.env[key] }
		options.Door = &door.Door{
			Keys: keys.NewStore(""), Limiter: door.NewLimiter(), Fetch: site.mollie.fetch, Public: twilioPublicURL,
		}
		options.Plans = server.NewPlans(fstest.MapFS{
			"payments.json": {Data: eventPlan("payments", "")}, "texts.json": {Data: eventPlan("texts", "")},
		}, options.Engine.Check)
		if err := options.Plans.Reload(); err != nil {
			t.Fatal(err)
		}
	})
	return site
}

// twilioText is a Twilio inbound text as a form, and its X-Twilio-Signature keyed with token over the address given.
func twilioText(token, address string) (string, string) {
	form := url.Values{
		"AccountSid": {"AC0123456789abcdef0123456789abcdef"}, "MessageSid": {"SM1342fe1b2c904d1ab04f0fc7a58abca9"},
		"From": {"+14017122661"}, "To": {"+15558675310"}, "Body": {"hello"},
	}
	mac := hmac.New(crypto.SHA1.New, []byte(token))
	mac.Write([]byte(signing.TwilioSigned(address, form)))
	return form.Encode(), base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func formHeaders(more map[string]string) map[string]string {
	headers := map[string]string{"Content-Type": formType + "; charset=utf-8"}
	maps.Copy(headers, more)
	return headers
}

// @obligation AC-1002
func TestAC1002AMollieFormNoticeReachesTheDoorThroughTheFullServer(t *testing.T) {
	s := newFormSite(t)
	s.mollie.set("tr_7UhSN1zuXS", "paid", false)
	none := s.post(molliePath, "status=paid", formHeaders(nil))
	if none.status != http.StatusBadRequest || none.body != sentenceOf(door.NoDeliveryID) {
		t.Fatalf("a Mollie notice with no id gave %d %s", none.status, none.body)
	}
	expect(t, "runs after a notice with no id", s.runCount(), 0)
	notice := "id=tr_7UhSN1zuXS&status=paid&amount=999.00"
	first := s.post(molliePath, notice, formHeaders(nil))
	runID := field(t, first.body, "runId")
	if first.status != http.StatusAccepted || runID == "" {
		t.Fatalf("a Mollie notice with an id gave %d %s", first.status, first.body)
	}
	again := s.post(molliePath, notice, formHeaders(nil))
	if again.status != http.StatusAccepted || field(t, again.body, "runId") != runID {
		t.Fatalf("the same notice again gave %d %s", again.status, again.body)
	}
	expect(t, "runs for one payment id sent twice", s.runCount(), 1)
	run, _, err := s.store.LoadRun(runID)
	if fields, _ := run.Input.(map[string]any); err != nil || len(fields) != 1 || fields["id"] != "tr_7UhSN1zuXS" {
		t.Fatalf("the run input is %v (%v), want only the payment id", run.Input, err)
	}
}

// @obligation AC-1002
func TestAC1002ATwilioFormIsCheckedForItsSignatureBeforeItsBodyIsUsed(t *testing.T) {
	s := newFormSite(t)
	body, signature := twilioText(twilioHookToken, twilioPublicURL+twilioHookPath)
	for name, sent := range map[string]map[string]string{
		"unsigned":              {twilioTokenHead: "tok-unsigned"},
		"a made-up signature":   {twilioTokenHead: "tok-made-up", signing.TwilioSignatureHeader: "bm90LWEtc2lnbmF0dXJl"},
		"signed for local host": {twilioTokenHead: "tok-local", signing.TwilioSignatureHeader: localSignature()},
	} {
		got := s.post(twilioHookPath, body, formHeaders(sent))
		if got.status != http.StatusUnauthorized || got.body != sentenceOf(signing.Refused) {
			t.Errorf("a Twilio form %s gave %d %s", name, got.status, got.body)
		}
	}
	expect(t, "runs after refused Twilio forms", s.runCount(), 0)
	if strings.Contains(s.log.String(), "hello") {
		t.Error("a refused Twilio form's body reached the log")
	}
	good := s.post(twilioHookPath, body, formHeaders(map[string]string{
		twilioTokenHead: "tok-good", signing.TwilioSignatureHeader: signature,
	}))
	if good.status != http.StatusAccepted || field(t, good.body, "runId") == "" {
		t.Fatalf("a rightly signed Twilio form gave %d %s", good.status, good.body)
	}
	expect(t, "runs after the signed Twilio form", s.runCount(), 1)
}

func localSignature() string {
	_, signature := twilioText(twilioHookToken, "http://127.0.0.1:4317"+twilioHookPath)
	return signature
}

// @obligation AC-1002
func TestAC1002OnlyAFormPostToOneWebhookIsLetPastTheJSONCheck(t *testing.T) {
	s := newFormSite(t)
	s.mollie.set("tr_1", "paid", false)
	for _, path := range []string{runsPath, molliePath + "/replay", "/webhooks/", "/webhooks"} {
		got := s.post(path, "id=tr_1", formHeaders(nil))
		if got.status != http.StatusUnsupportedMediaType {
			t.Errorf("a form POST to %s gave %d %s, want 415", path, got.status, got.body)
		}
	}
	if got := s.post(molliePath, "id=tr_1", formHeaders(map[string]string{"Origin": evilPage})); got.status !=
		http.StatusForbidden {
		t.Errorf("a form to a webhook from a page on another origin gave %d %s, want 403", got.status, got.body)
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPut, s.url+molliePath,
		strings.NewReader("id=tr_1"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", formType)
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	closeBody(resp)
	if resp.StatusCode < http.StatusBadRequest {
		t.Errorf("a form PUT to a webhook gave %d, want it refused", resp.StatusCode)
	}
	expect(t, "runs after the refused requests", s.runCount(), 0)
}
