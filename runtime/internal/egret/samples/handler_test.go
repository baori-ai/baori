package samples

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

const (
	person      = "01J0000000000000000000000A"
	project     = "acme"
	server      = "srv-1"
	egretOrigin = "https://egret.example"
)

// memPolicies holds one current policy.
type memPolicies struct{ current []byte }

func (m *memPolicies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: chain.DigestOf(m.current), Payload: m.current}, true, nil
}

func (m *memPolicies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (m *memPolicies) Append(chain.Signed) error                   { return nil }
func (m *memPolicies) History() ([]chain.Signed, error)            { return nil, nil }

type clock struct{ now *time.Time }

func (c clock) Now() time.Time                             { return *c.now }
func (c clock) Sleep(context.Context, time.Duration) error { return nil }

// fixture is the samples handler set up with fakes: Egret's statement key, a policy holding person with a staging and
// a production environment, a passkey registered to person, and a folder of shadow answers.
type fixture struct {
	at       *time.Time
	links    int
	signer   dsse.Signer
	passkeys *seams.FakePasskeyVerifier
	logs     *bytes.Buffer
	handler  http.Handler
	options  Options
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	signer, err := dsse.NewSigner("egret-statement", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatalf("making a signer: %v", err)
	}
	now := func() time.Time { return at }
	passkeys := &seams.FakePasskeyVerifier{Now: now, RPID: "srv.example", Credentials: map[string]string{
		hex.EncodeToString([]byte("credential")): person,
	}}
	spent, err := viewlink.OpenSpent(filepath.Join(t.TempDir(), "spent.json"), now)
	if err != nil {
		t.Fatalf("opening spent links: %v", err)
	}
	policy, _ := json.Marshal(contract.TrustPolicy{
		Project: project, Keys: []contract.TrustPolicyKeysItem{{Person: person}},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{"staging": {}, "production": {}},
	})
	limiter := chain.NewLimiter(clock{now: &at})
	limiter.PerMinute = 1000
	logs := &bytes.Buffer{}
	f := &fixture{at: &at, signer: signer, passkeys: passkeys, logs: logs}
	f.options = Options{
		View: viewlink.Options{
			Now: now,
			Keys: func(context.Context) ([]dsse.Key, error) {
				return []dsse.Key{{ID: "egret-statement", Scheme: dsse.SchemeECDSAP256SHA256, Public: &key.PublicKey}}, nil
			},
			Policies: &memPolicies{current: policy}, People: &seams.FakePeopleStore{}, Passkeys: passkeys, Spent: spent,
			Limiter: limiter, EgretOrigin: egretOrigin, Server: server, Log: slog.New(slog.NewJSONHandler(logs, nil)),
			Counts: &viewlink.Counts{},
		},
		Dir: t.TempDir(),
	}
	f.handler = NewHandler(f.options)
	return f
}

// linkOf is a valid link for person and purpose and environment, with its own nonce.
func (f *fixture) linkOf(purpose, environment string) contract.ViewLink {
	f.links++
	return contract.ViewLink{
		Nonce: "nonce-" + strings.Repeat("a", 20) + strconv.Itoa(f.links), Person: person, Environment: environment,
		Purpose:   purpose,
		Audience:  contract.ViewLinkAudience{Project: project, Server: server},
		IssuedAt:  contract.UtcTime(f.at.Format(time.RFC3339)),
		ExpiresAt: contract.UtcTime(f.at.Add(viewlink.MaxLife).Format(time.RFC3339)),
	}
}

// post sends a link with a valid passkey answer to a route.
func (f *fixture) post(t *testing.T, route string, link contract.ViewLink) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(link)
	envelope, err := f.signer.Sign(dsse.PayloadTypeC9ViewLink, raw)
	if err != nil {
		t.Fatalf("signing a link: %v", err)
	}
	c, err := f.passkeys.Challenge(t.Context(), seams.PurposeView, link.Nonce)
	if err != nil {
		t.Fatalf("making a challenge: %v", err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	body, _ := json.Marshal(map[string]string{
		"challenge_id": c.ID, "credential_id": b64([]byte("credential")), "client_data_json": b64([]byte("{}")),
		"authenticator_data": b64([]byte("auth")), "signature": b64(c.Bytes),
	})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, route, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(chain.ViewLinkHeader, base64.RawURLEncoding.EncodeToString(envelope))
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	return rec
}

func (f *fixture) get(t *testing.T, route string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, route, nil))
	return rec
}

// answerOf reads an answered samples view.
func answerOf(t *testing.T, rec *httptest.ResponseRecorder) Answer {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s, want an answer", rec.Code, rec.Body.String())
	}
	var answer Answer
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatalf("got body %s, want an answer: %v", rec.Body.String(), err)
	}
	return answer
}

// refusal is the JSON of a refused view.
type refusal struct {
	Code     string `json:"code"`
	Sentence string `json:"sentence"`
}

// keep writes one shadow answer file the way internal/shadow keeps it.
func keep(t *testing.T, dir, name string, at time.Time, agent, run string) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{
		"tenant": "tenant-secret-id", "agent": agent, "run": run, "input": json.RawMessage(`{"q":"hello"}`),
		"before": json.RawMessage(`"old answer"`), "after": json.RawMessage(`"new answer"`), "at": at,
	})
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
		t.Fatalf("keeping a sample: %v", err)
	}
}

// @obligation AC-52
// TestAC52ASamplesLinkServesTheShadowSamplesNewestFirstAndLogsTheView proves a samples link bound to a viewer's
// passkey gets the kept shadow samples, newest first and no more than the bound, without the tenant, and the view is
// logged with the person and purpose and counted, with no sample text in the log.
func TestAC52ASamplesLinkServesTheShadowSamplesNewestFirstAndLogsTheView(t *testing.T) {
	f := newFixture(t)
	for i := range Newest + 5 {
		keep(t, f.options.Dir, "a"+strconv.Itoa(i)+".json", f.at.Add(time.Duration(i)*time.Minute), "support",
			"run-"+strconv.Itoa(i))
	}
	rec := f.post(t, "/_baori/v1/samples", f.linkOf("samples", "staging"))
	answer := answerOf(t, rec)
	if answer.State != StateReady || len(answer.Samples) != Newest || answer.Samples[0].Run != "run-24" ||
		answer.Samples[0].After != `"new answer"` || answer.Samples[0].Input != `{"q":"hello"}` {
		t.Fatalf("got %+v, want the newest %d samples, newest first", answer, Newest)
	}
	if strings.Contains(rec.Body.String(), "tenant-secret-id") {
		t.Fatalf("got %s, want no tenant", rec.Body.String())
	}
	checkLogged(t, f)
}

// checkLogged fails unless the one answered view is logged by person and purpose and counted, with no sample text.
func checkLogged(t *testing.T, f *fixture) {
	t.Helper()
	logs := f.logs.String()
	if !strings.Contains(logs, `"msg":"viewing link answered"`) || !strings.Contains(logs, `"purpose":"samples"`) ||
		!strings.Contains(logs, person) || strings.Contains(logs, "new answer") || f.options.View.Counts.Answered() != 1 {
		t.Fatalf("got log %s, want the view logged by person and purpose with no sample text", logs)
	}
}

// @obligation AC-52
// TestAC52WithNoShadowReportThePageSaysNoSampleRunsAreReadyYet proves no folder, an empty folder and a folder of
// files that are not samples all answer the state none, whose page sentence says no sample runs are ready yet.
func TestAC52WithNoShadowReportThePageSaysNoSampleRunsAreReadyYet(t *testing.T) {
	f := newFixture(t)
	if got := answerOf(t, f.post(t, "/_baori/v1/samples", f.linkOf("samples", "staging"))); got.State != StateNone ||
		len(got.Samples) != 0 {
		t.Fatalf("got %+v, want none for an empty folder", got)
	}
	if err := os.WriteFile(filepath.Join(f.options.Dir, "junk.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.options.Dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := answerOf(t, f.post(t, "/_baori/v1/samples", f.linkOf("samples", "staging"))); got.State != StateNone {
		t.Fatalf("got %+v, want none for files that are not samples", got)
	}
	f.options.Dir = ""
	f.handler = NewHandler(f.options)
	if got := answerOf(t, f.post(t, "/_baori/v1/samples", f.linkOf("samples", "staging"))); got.State != StateNone {
		t.Fatalf("got %+v, want none with shadow mode off", got)
	}
	if !strings.Contains(viewlink.SamplesSentences()[viewlink.CodeSamplesNone], "No sample runs are ready yet.") {
		t.Fatal("want the fixed sentence for no samples")
	}
	body := f.get(t, "/_baori/v1/samples").Body.String()
	if !strings.Contains(body, `data-code="samples-none"`) || !strings.Contains(body, `data-kind="samples"`) {
		t.Fatalf("got %s, want the page to carry the no-samples sentence", body)
	}
}

// @obligation AC-52
// TestAC52AUsedOrExpiredLinkEndsOnTheNamesPagesClosingSentence proves a samples link works once and a used or an
// expired link ends on the same single sentence the names page shows, with no purpose other than samples opening it.
func TestAC52AUsedOrExpiredLinkEndsOnTheNamesPagesClosingSentence(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf("samples", "staging")
	answerOf(t, f.post(t, "/_baori/v1/samples", link))
	used := f.post(t, "/_baori/v1/samples", link)
	var body refusal
	_ = json.Unmarshal(used.Body.Bytes(), &body)
	want := viewlink.Sentences()[chain.CodeViewLinkUsed]
	if used.Code != http.StatusGone || body.Code != chain.CodeViewLinkUsed || body.Sentence != want {
		t.Fatalf("got %d %s, want 410 view-link-used with %q", used.Code, used.Body.String(), want)
	}
	late := f.linkOf("samples", "staging")
	*f.at = f.at.Add(viewlink.MaxLife + viewlink.Skew + time.Second)
	expired := f.post(t, "/_baori/v1/samples", late)
	_ = json.Unmarshal(expired.Body.Bytes(), &body)
	if expired.Code != http.StatusGone || body.Code != chain.CodeViewLinkExpired || body.Sentence != want {
		t.Fatalf("got %d %s, want the same sentence for an expired link", expired.Code, expired.Body.String())
	}
	for _, purpose := range []string{"names", "compare"} {
		other := f.post(t, "/_baori/v1/samples", f.linkOf(purpose, "staging"))
		if other.Code != http.StatusBadRequest || !strings.Contains(other.Body.String(), chain.CodeViewLinkBad) {
			t.Fatalf("got %d %s, want %s refused on the samples route", other.Code, other.Body.String(), purpose)
		}
	}
}

// @obligation AC-52
// TestAC52ALongSampleIsCutAndAFileOutsideTheBoundIsNotRead proves a part over the bound is cut with a note, a file
// over the size bound and a directory are left out, and a name that is a symlink out of the folder is not followed.
func TestAC52ALongSampleIsCutAndAFileOutsideTheBoundIsNotRead(t *testing.T) {
	f := newFixture(t)
	long, _ := json.Marshal(strings.Repeat("x", MaxText*2))
	raw, _ := json.Marshal(map[string]any{
		"agent": "support", "run": "long", "after": json.RawMessage(long), "at": f.at,
	})
	if err := os.WriteFile(filepath.Join(f.options.Dir, "long.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	huge := append([]byte(`{"run":"huge","at":"2026-12-07T10:00:00Z","after":"`), make([]byte, MaxFile)...)
	if err := os.WriteFile(filepath.Join(f.options.Dir, "huge.json"), huge, 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.json")
	keep(t, filepath.Dir(outside), "outside.json", *f.at, "support", "outside")
	if err := os.Symlink(outside, filepath.Join(f.options.Dir, "link.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(f.options.Dir, "dir.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := answerOf(t, f.post(t, "/_baori/v1/samples", f.linkOf("samples", "staging")))
	if len(got.Samples) != 1 || got.Samples[0].Run != "long" || !got.Samples[0].Cut ||
		len([]rune(got.Samples[0].After)) != MaxText {
		t.Fatalf("got %+v, want the one long sample cut at %d characters", got, MaxText)
	}
}

// @obligation AC-53
// TestAC53TheSamplesPageReusesTheShellAndAddsNoConfirmButton proves the samples page is the shell's page with the one
// Show button and the same script as the comparison, framed by Egret's origin alone.
func TestAC53TheSamplesPageReusesTheShellAndAddsNoConfirmButton(t *testing.T) {
	f := newFixture(t)
	page := f.get(t, "/_baori/v1/samples")
	body := page.Body.String()
	if page.Code != http.StatusOK || !strings.Contains(body, "Baori by Eliyce") ||
		!strings.Contains(body, `src="`+pages.StaticPrefix+pages.CompareScript+`"`) ||
		strings.Count(body, "<button") != 1 || strings.Contains(strings.ToLower(body), "confirm</button") ||
		strings.Contains(body, "<script>") || !strings.Contains(body, `data-view-path="/_baori/v1/samples"`) {
		t.Fatalf("got %d %s, want the shell with one Show button", page.Code, body)
	}
	if csp := page.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors "+egretOrigin+";") ||
		page.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("got %v, want framed by Egret alone", page.Header())
	}
}

// @obligation AC-53
// TestAC53TheChangesPurposeStaysRefusedOnTheSamplesRoute proves a link for the retired changes purpose is refused.
func TestAC53TheChangesPurposeStaysRefusedOnTheSamplesRoute(t *testing.T) {
	f := newFixture(t)
	retired := f.post(t, "/_baori/v1/samples", f.linkOf("changes", "staging"))
	body := retired.Body.String()
	if retired.Code != http.StatusBadRequest || !strings.Contains(body, chain.CodeViewLinkPurposeRetired) {
		t.Fatalf("got %d %s, want the changes purpose still refused", retired.Code, body)
	}
}
