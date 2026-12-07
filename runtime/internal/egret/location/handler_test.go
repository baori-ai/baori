package location

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The names the tests use more than once.
const (
	fieldName  = "name"
	place      = "eu-main"
	staging    = "staging"
	qa         = "qa"
	person     = "person"
	strictBot  = "strict-bot"
	tester     = "tester"
	stranger   = "stranger"
	locations  = "/_baori/v1/locations/"
	attachPath = locations + place + "/environments/"
)

// now is the fixed clock every location test reads.
var now = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed test clock

func clockNow() time.Time { return now }

// signerKey is one test key: its signer and its trust-policy entry.
type signerKey struct {
	signer dsse.Signer
	entry  contract.TrustPolicyKeysItem
}

// world is a trust policy with four keys, and the signers that verify under it as policyapi.Signers does: a person's
// strict presence key, a strict key with no presence, a test key and a key the policy does not list.
type world struct {
	keys   map[string]signerKey
	policy contract.TrustPolicy
}

func newWorld(t *testing.T) world {
	t.Helper()
	w := world{keys: map[string]signerKey{}}
	for name, shape := range map[string]struct {
		scope    []string
		presence bool
	}{
		person: {[]string{chain.ScopeStrict}, true}, strictBot: {[]string{chain.ScopeStrict}, false},
		tester: {[]string{chain.ScopeTest}, true}, stranger: {[]string{chain.ScopeStrict}, true},
	} {
		w.keys[name] = newKey(t, name, shape.scope, shape.presence)
	}
	w.policy = contract.TrustPolicy{
		Project: "P-01M89HTRXP29V1Q0SWGP814FR5",
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			staging: {Rules: "test"}, qa: {Rules: rulesStrict},
		},
	}
	for _, name := range []string{person, strictBot, tester} {
		w.policy.Keys = append(w.policy.Keys, w.keys[name].entry)
	}
	return w
}

func newKey(t *testing.T, name string, scope []string, presence bool) signerKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	id := chain.DigestOf(der)
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	return signerKey{signer: signer, entry: contract.TrustPolicyKeysItem{
		KeyID: contract.Digest(id), Algorithm: "ecdsa-p256-sha256", PublicKey: base64.StdEncoding.EncodeToString(der),
		Person: "01J000000000000000000" + strings.ToUpper(name[:1]) + "PRSN", Presence: presence, Scope: scope,
		Label: name,
	}}
}

// signers verifies a bundle under the strict and test keys of the policy and says who signed, as policyapi does.
func (w world) signers(_ context.Context, bundle []byte, pt dsse.PayloadType) (seams.SignedBy, error) {
	by := seams.SignedBy{Kind: seams.SignerTestKey, PolicyDigest: "sha256:" + strings.Repeat("2", 64), Policy: w.policy}
	for _, scope := range []string{chain.ScopeStrict, chain.ScopeTest} {
		keys, err := chain.KeySetOf(w.policy, scope)
		if err != nil {
			return seams.SignedBy{}, err
		}
		if _, verified, err := dsse.VerifyBundle(bundle, keys, string(pt)); err == nil {
			by.KeyIDs = append(by.KeyIDs, verified...)
		}
	}
	if len(by.KeyIDs) == 0 {
		return seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted)
	}
	for _, key := range w.policy.Keys {
		if slices.Contains(by.KeyIDs, string(key.KeyID)) {
			by.Persons = append(by.Persons, key.Person)
		}
	}
	return by, nil
}

// request is a location request for staging and production, issued ten seconds ago and good for 200 seconds more.
func request(nonce string) map[string]any {
	return map[string]any{
		"location": place, "account": "123456789012", "region": "eu-west-1",
		"environments": []any{
			map[string]any{fieldName: staging, Production: false},
			map[string]any{fieldName: qa, Production: false},
			map[string]any{fieldName: Production, Production: true, "log_retention_days": 90},
		},
		"nonce": nonce, "issued_at": now.Add(-10 * time.Second).Format(time.RFC3339),
		"expires_at": now.Add(200 * time.Second).Format(time.RFC3339), "contract_version": "1",
	}
}

// only keeps the environments of a request with these names.
func only(doc map[string]any, names ...string) map[string]any {
	var kept []any
	for _, environment := range doc["environments"].([]any) {
		if slices.Contains(names, environment.(map[string]any)[fieldName].(string)) {
			kept = append(kept, environment)
		}
	}
	doc["environments"] = kept
	return doc
}

// bundle signs a document with a key as a Sigstore bundle v0.3 of the location-request payload type.
func (w world) bundle(t *testing.T, key string, doc any) []byte {
	t.Helper()
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := w.keys[key].signer.Sign(dsse.PayloadTypeLocationRequest, payload)
	if err != nil {
		t.Fatal(err)
	}
	return wrap(envelope)
}

func wrap(envelope []byte) []byte {
	raw, _ := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": json.RawMessage(envelope)})
	return raw
}

// fakeDriver records the calls the gate makes and makes a memory key inside AttachEnvironment, as the AWS driver does.
// fail makes the next attach fail with an error that carries the memory key and an ARN holding it.
type fakeDriver struct {
	drivers.Driver
	mu        sync.Mutex
	locations []drivers.Location
	attached  []drivers.Environment
	keys      []string
	fail      bool
}

func (d *fakeDriver) CreateLocation(_ context.Context, location drivers.Location) (drivers.LocationRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.locations = append(d.locations, location)
	return drivers.LocationRef{ID: location.Account + ":" + location.Region}, nil
}

func (d *fakeDriver) AttachEnvironment(_ context.Context, location drivers.LocationRef, environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	key := base64.StdEncoding.EncodeToString(raw)
	d.keys = append(d.keys, key)
	if d.fail {
		d.fail = false
		return drivers.EnvironmentRef{}, errors.New("CreateSecret failed for arn:aws:secretsmanager:eu-west-1:" +
			"123456789012:secret:baori/" + environment.Name + " with SecretString " + key)
	}
	d.attached = append(d.attached, environment)
	return drivers.EnvironmentRef{Location: location, ID: "baori-env-" + environment.Name}, nil
}

func (d *fakeDriver) calls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.locations) + len(d.attached)
}

// rig is the two handlers on one mux, with their driver, replay folder and audit buffer.
type rig struct {
	mux    *http.ServeMux
	driver *fakeDriver
	audit  *bytes.Buffer
	dir    string
}

func newRig(t *testing.T, w world, names Namer) rig {
	t.Helper()
	return rigIn(t, w, names, t.TempDir(), &fakeDriver{})
}

func rigIn(t *testing.T, w world, names Namer, dir string, driver *fakeDriver) rig {
	t.Helper()
	audit := &bytes.Buffer{}
	o := Options{
		Signers: w.signers, Driver: driver, Nonces: &NonceFiles{Dir: dir}, Audit: &AuditLog{W: audit},
		Company: "acme", Names: names, Now: clockNow,
		Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}},
	}
	mux := http.NewServeMux()
	mux.Handle(chain.LocationPattern, NewCreateHandler(o))
	mux.Handle(chain.LocationEnvironmentPattern, NewAttachHandler(o))
	return rig{mux: mux, driver: driver, audit: audit, dir: dir}
}

// sent is what a handler answered, with the raw bytes.
type sent struct {
	status int
	code   string
	raw    []byte
	header http.Header
}

func (r rig) put(t *testing.T, path, contentType string, body []byte) sent {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.mux.ServeHTTP(w, req)
	raw, _ := io.ReadAll(w.Body)
	out := sent{status: w.Code, raw: raw, header: w.Header()}
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &refusal)
	out.code = refusal.Code
	return out
}

func (r rig) send(t *testing.T, path string, body []byte) sent {
	t.Helper()
	return r.put(t, path, dsse.BundleMediaType, body)
}

func (s sent) is(t *testing.T, status int, code string) {
	t.Helper()
	if s.status != status || s.code != code {
		t.Fatalf("got %d %q (%s), want %d %q", s.status, s.code, s.raw, status, code)
	}
}

// records reads the audit lines.
func (r rig) records(t *testing.T) []AuditRecord {
	t.Helper()
	var out []AuditRecord
	for line := range strings.SplitSeq(strings.TrimSpace(r.audit.String()), "\n") {
		var record AuditRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("audit line %q: %v", line, err)
		}
		out = append(out, record)
	}
	return out
}

func nonce(n int) string {
	return "Zx8q2v7mF0xYp3LkT9wZb" + strings.Repeat(string("abcdefghij"[n]), 3)
}

// @obligation AC-33
func TestAC33UnsignedOrBadlySignedCallersAreRefused(t *testing.T) {
	w := newWorld(t)
	r := newRig(t, w, nil)
	doc := only(request(nonce(0)), staging)
	payload, _ := json.Marshal(doc)
	unsigned := wrap([]byte(`{"payloadType":"` + string(dsse.PayloadTypeLocationRequest) + `","payload":"` +
		base64.StdEncoding.EncodeToString(payload) + `","signatures":[]}`))
	r.send(t, locations+place, []byte(`{"location":"eu-main"}`)).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	r.send(t, locations+place, unsigned).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	r.put(t, locations+place, "application/json", w.bundle(t, person, doc)).
		is(t, http.StatusBadRequest, chain.CodeWrongMediaType)
	r.send(t, locations+place, w.bundle(t, stranger, doc)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.send(t, attachPath+staging, w.bundle(t, stranger, doc)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	withKey := only(request(nonce(1)), staging)
	withKey["memory_key"] = "never"
	r.send(t, locations+place, w.bundle(t, person, withKey)).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	if r.driver.calls() != 0 {
		t.Fatalf("the driver ran %d times for refused calls", r.driver.calls())
	}
}

// @obligation AC-33
//
// qa is strict: a test key alone is refused on attach and on a create that covers it, and an environment
// the trust policy does not list is refused for any key. A test key is enough for the test environment,
// and a strict key with no presence for the strict one.
func TestAC33ACallerTheEnvironmentTrustPolicyDoesNotAllowIsRefused(t *testing.T) {
	w := newWorld(t)
	r := newRig(t, w, nil)
	r.send(t, attachPath+qa, w.bundle(t, tester, only(request(nonce(0)), qa))).
		is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	r.send(t, locations+place, w.bundle(t, tester, only(request(nonce(1)), staging, qa))).
		is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	unlisted := request(nonce(2))
	unlisted["environments"] = []any{map[string]any{fieldName: "dev", Production: false}}
	r.send(t, attachPath+"dev", w.bundle(t, person, unlisted)).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	if r.driver.calls() != 0 {
		t.Fatalf("the driver ran %d times for refused calls", r.driver.calls())
	}
	r.send(t, attachPath+staging, w.bundle(t, tester, only(request(nonce(3)), staging))).is(t, http.StatusCreated, "")
	r.send(t, attachPath+qa, w.bundle(t, strictBot, only(request(nonce(4)), qa))).is(t, http.StatusCreated, "")
}

// @obligation AC-33
//
// An environment named production is production, whatever its flag says.
func TestAC33AProductionCallWithoutAPresentPersonIsRefused(t *testing.T) {
	w := newWorld(t)
	r := newRig(t, w, nil)
	for i, key := range []string{strictBot, tester} {
		r.send(t, attachPath+Production, w.bundle(t, key, only(request(nonce(i)), Production))).
			is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	}
	r.send(t, locations+place, w.bundle(t, strictBot, request(nonce(2)))).
		is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	flagged := only(request(nonce(3)), Production)
	flagged["environments"].([]any)[0].(map[string]any)[Production] = false
	r.send(t, attachPath+Production, w.bundle(t, strictBot, flagged)).
		is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	if r.driver.calls() != 0 {
		t.Fatalf("the driver ran %d times for refused calls", r.driver.calls())
	}
	r.send(t, locations+place, w.bundle(t, person, request(nonce(4)))).is(t, http.StatusCreated, "")
	r.send(t, attachPath+Production, w.bundle(t, person, request(nonce(5)))).is(t, http.StatusCreated, "")
	got := r.driver.attached[0]
	if got.Name != Production || got.Company != "acme" || got.Tags[TagProduction] != "true" ||
		got.Tags[TagLogRetentionDays] != "90" {
		t.Fatalf("the driver got %+v, want production with its retention", got)
	}
}

// @obligation AC-33
//
// The replay guard is kept on disk, so a restarted connector still refuses a replayed request.
func TestAC33OtherPlacesExpiredAndReplayedRequestsAreRefused(t *testing.T) {
	w := newWorld(t)
	dir := t.TempDir()
	r := rigIn(t, w, nil, dir, &fakeDriver{})
	doc := request(nonce(0))
	r.send(t, locations+"eu-other", w.bundle(t, person, doc)).is(t, http.StatusConflict, chain.CodeLocationOtherLocation)
	r.send(t, locations+"EU", w.bundle(t, person, doc)).is(t, http.StatusConflict, chain.CodeLocationOtherLocation)
	r.send(t, attachPath+"dev", w.bundle(t, person, doc)).is(t, http.StatusConflict, chain.CodeLocationOtherEnvironment)
	r.send(t, attachPath+"Dev", w.bundle(t, person, doc)).is(t, http.StatusConflict, chain.CodeLocationOtherEnvironment)
	for _, times := range [][2]time.Duration{{-400 * time.Second, -200 * time.Second}, {0, 301 * time.Second}} {
		expired := request(nonce(1))
		expired["issued_at"] = now.Add(times[0]).Format(time.RFC3339)
		expired["expires_at"] = now.Add(times[1]).Format(time.RFC3339)
		r.send(t, locations+place, w.bundle(t, person, expired)).
			is(t, http.StatusConflict, chain.CodeLocationRequestExpired)
	}
	signed := w.bundle(t, person, doc)
	r.send(t, locations+place, signed).is(t, http.StatusCreated, "")
	r.send(t, attachPath+staging, signed).is(t, http.StatusCreated, "")
	r.send(t, locations+place, signed).is(t, http.StatusConflict, chain.CodeLocationRequestReplayed)
	r.send(t, attachPath+staging, signed).is(t, http.StatusConflict, chain.CodeLocationRequestReplayed)
	restarted := rigIn(t, w, nil, dir, &fakeDriver{})
	restarted.send(t, attachPath+staging, signed).is(t, http.StatusConflict, chain.CodeLocationRequestReplayed)
	restarted.send(t, attachPath+Production, signed).is(t, http.StatusCreated, "")
}

// @obligation AC-33
func TestAC33ADriverFailureLetsTheSameRequestFinishTheCall(t *testing.T) {
	w := newWorld(t)
	r := rigIn(t, w, nil, t.TempDir(), &fakeDriver{fail: true})
	signed := w.bundle(t, person, request(nonce(0)))
	r.send(t, attachPath+staging, signed).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.send(t, attachPath+staging, signed).is(t, http.StatusCreated, "")
	r.send(t, attachPath+staging, signed).is(t, http.StatusConflict, chain.CodeLocationRequestReplayed)
}

// @obligation AC-33
func TestAC33EveryAllowedCallIsAuditedWithWhoWhenAndWhichEnvironment(t *testing.T) {
	w := newWorld(t)
	r := newRig(t, w, nil)
	doc := request(nonce(0))
	r.send(t, locations+place, w.bundle(t, person, doc)).is(t, http.StatusCreated, "")
	r.send(t, attachPath+qa, w.bundle(t, strictBot, doc)).is(t, http.StatusCreated, "")
	r.send(t, attachPath+Production, w.bundle(t, strictBot, doc)).
		is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	records := r.records(t)
	if len(records) != 3 {
		t.Fatalf("got %d audit records, want 3", len(records))
	}
	want := []AuditRecord{
		{
			At: now, Event: EventLocationCreated, Location: place, Environments: []string{staging, qa, Production},
			KeyID: string(w.keys[person].entry.KeyID), Person: w.keys[person].entry.Person,
		},
		{
			At: now, Event: EventEnvironmentAttached, Location: place, Environments: []string{qa},
			KeyID: string(w.keys[strictBot].entry.KeyID), Person: w.keys[strictBot].entry.Person,
		},
		{
			At: now, Event: EventLocationRefused, Code: chain.CodeLocationNeedsPerson, Location: place,
			Environments: []string{Production}, KeyID: string(w.keys[strictBot].entry.KeyID),
			Person: w.keys[strictBot].entry.Person,
		},
	}
	for i, record := range records {
		if !sameRecord(record, want[i]) {
			t.Fatalf("record %d is %+v, want %+v", i, record, want[i])
		}
	}
}

// sameRecord compares an audit record with the one wanted; it must name a request digest.
func sameRecord(got, want AuditRecord) bool {
	return strings.HasPrefix(got.Digest, "sha256:") && got.At.Equal(want.At) && got.Event == want.Event &&
		got.Code == want.Code && got.Location == want.Location && slices.Equal(got.Environments, want.Environments) &&
		got.KeyID == want.KeyID && got.Person == want.Person
}

// checkAnswer checks an answer against location-upload.json LocationAnswer, and a refusal against its Refusal.
func checkAnswer(t *testing.T, s sent) {
	t.Helper()
	c, err := contract.New(contract.Writer)
	if err != nil {
		t.Fatal(err)
	}
	def := "LocationAnswer"
	if s.status >= http.StatusBadRequest {
		def = "Refusal"
	}
	if err := c.CheckBytes("location-upload", def, s.raw); err != nil {
		t.Fatalf("the answer %s is not a %s: %v", s.raw, def, err)
	}
}

// leakyNamer names real resources and, beside them, what a careless namer could give: an ARN, a value with a colon,
// a kind the contract does not know and a repeat.
func leakyNamer(secret func() string) Namer {
	return func(_ drivers.LocationRef, environment drivers.EnvironmentRef) []Resource {
		return []Resource{
			{Kind: KindExecutionRole, Name: environment.ID + "-run"},
			{Kind: KindRunDatabase, Name: environment.ID + "-db"},
			{Kind: KindQueue, Name: environment.ID + "-queue"},
			{Kind: KindDeadLetterQueue, Name: environment.ID + "-dlq"},
			{Kind: KindSecretsPath, Name: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:" + secret()},
			{Kind: KindSecretsPath, Name: "baori/staging?value=" + secret()},
			{Kind: "memory-key", Name: "mk"},
			{Kind: KindQueue, Name: environment.ID + "-queue"},
		}
	}
}

// @obligation AC-35
func TestAC35TheAnswerNamesCreatedResourcesOnly(t *testing.T) {
	w := newWorld(t)
	driver := &fakeDriver{}
	r := rigIn(t, w, leakyNamer(func() string { return driver.keys[len(driver.keys)-1] }), t.TempDir(), driver)
	doc := request(nonce(0))
	created := r.send(t, locations+place, w.bundle(t, person, doc))
	created.is(t, http.StatusCreated, "")
	checkAnswer(t, created)
	attached := r.send(t, attachPath+staging, w.bundle(t, person, doc))
	attached.is(t, http.StatusCreated, "")
	checkAnswer(t, attached)
	var answer Answer
	if err := json.Unmarshal(attached.raw, &answer); err != nil {
		t.Fatal(err)
	}
	want := []Resource{
		{KindLocation, place},
		{KindSecretsPath, "baori/staging"},
		{KindExecutionRole, "baori-env-staging-run"},
		{KindRunDatabase, "baori-env-staging-db"},
		{KindQueue, "baori-env-staging-queue"},
		{KindDeadLetterQueue, "baori-env-staging-dlq"},
	}
	if answer.Location != place || answer.Environment != staging || !slices.Equal(answer.Resources, want) {
		t.Fatalf("got %+v, want %v", answer, want)
	}
	if strings.Contains(string(attached.raw), "arn:") || strings.Contains(string(attached.raw), ":") &&
		strings.Contains(string(attached.raw), "secretsmanager") {
		t.Fatalf("the answer carries an ARN: %s", attached.raw)
	}
}

// @obligation AC-35
func TestAC35TheMemoryKeyNeverReachesAnAnswerTheAuditALogOrAnError(t *testing.T) {
	w := newWorld(t)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(io.Discard) })
	driver := &fakeDriver{fail: true}
	r := rigIn(t, w, leakyNamer(func() string { return driver.keys[len(driver.keys)-1] }), t.TempDir(), driver)
	signed := w.bundle(t, person, request(nonce(0)))
	failed := r.send(t, attachPath+Production, signed)
	failed.is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	checkAnswer(t, failed)
	answered := r.send(t, attachPath+Production, signed)
	answered.is(t, http.StatusCreated, "")
	checkAnswer(t, answered)
	if len(driver.keys) != 2 {
		t.Fatalf("the driver made %d memory keys, want 2", len(driver.keys))
	}
	seen := string(failed.raw) + string(answered.raw) + r.audit.String() + logged.String() +
		headerText(failed.header) + headerText(answered.header)
	for _, key := range driver.keys {
		raw, _ := base64.StdEncoding.DecodeString(key)
		for _, form := range []string{key, base64.RawURLEncoding.EncodeToString(raw), string(raw)} {
			if strings.Contains(seen, form) {
				t.Fatalf("the memory key reached what the gate gives out: %s", seen)
			}
		}
	}
	for _, internal := range []string{"arn:", "CreateSecret", "SecretString", "123456789012"} {
		if strings.Contains(string(failed.raw)+r.audit.String(), internal) {
			t.Fatalf("a driver error detail %q leaked: %s %s", internal, failed.raw, r.audit.String())
		}
	}
}

func headerText(header http.Header) string {
	var out strings.Builder
	for name, values := range header {
		out.WriteString(name + ": " + strings.Join(values, ",") + "\n")
	}
	return out.String()
}
