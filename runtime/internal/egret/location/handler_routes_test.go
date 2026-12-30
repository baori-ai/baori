package location

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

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
	if got.Name != Production || got.Company != testCompany || got.Tags[TagProduction] != "true" ||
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
			{Kind: KindSecretsPath, Name: "baori/" + environment.ID},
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
		{KindExecutionRole, "baori-env-staging-run"},
		{KindRunDatabase, "baori-env-staging-db"},
		{KindQueue, "baori-env-staging-queue"},
		{KindDeadLetterQueue, "baori-env-staging-dlq"},
		{KindSecretsPath, "baori/baori-env-staging"},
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
