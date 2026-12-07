package location

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// signedAs is who signed when the given keys of the world verified.
func (w world) signedAs(names ...string) seams.SignedBy {
	by := seams.SignedBy{Policy: w.policy}
	for _, name := range names {
		by.KeyIDs = append(by.KeyIDs, string(w.keys[name].entry.KeyID))
	}
	return by
}

func environment(name string, production bool) contract.LocationRequestLocationEnvironmentDef {
	return contract.LocationRequestLocationEnvironmentDef{Name: name, Production: production}
}

// whoCase is one signer and the environments a call covers, with the code the gate answers.
type whoCase struct {
	name    string
	by      seams.SignedBy
	want    string
	covered []contract.LocationRequestLocationEnvironmentDef
}

func covering(name string, by seams.SignedBy, want string, covered ...contract.LocationRequestLocationEnvironmentDef,
) whoCase {
	return whoCase{name: name, by: by, want: want, covered: covered}
}

// @obligation AC-33
func TestAC33EachEnvironmentTrustPolicyDecidesWhoMayCall(t *testing.T) {
	w := newWorld(t)
	for _, c := range []whoCase{
		covering("test key on a test environment", w.signedAs(tester), "", environment(staging, false)),
		covering("test key on a strict environment", w.signedAs(tester), chain.CodeSignerNotTrusted,
			environment(qa, false)),
		covering("strict key on a strict environment", w.signedAs(strictBot), "", environment(qa, false)),
		covering("an unlisted environment", w.signedAs(person), chain.CodeSignerNotTrusted, environment("dev", false)),
		covering("no key at all", w.signedAs(), chain.CodeSignerNotTrusted, environment(staging, false)),
		covering("production by a strict key without presence", w.signedAs(strictBot), chain.CodeLocationNeedsPerson,
			environment(Production, true)),
		covering("production by a test presence key", w.signedAs(tester), chain.CodeLocationNeedsPerson,
			environment(Production, true)),
		covering("a flagged production environment", w.signedAs(strictBot), chain.CodeLocationNeedsPerson,
			environment(staging, true)),
		covering("production by a person", w.signedAs(person), "", environment(Production, true)),
		covering("a person and a bot co-signing everything", w.signedAs(strictBot, person), "",
			environment(staging, false), environment(qa, false), environment(Production, true)),
	} {
		if got := allowed(c.by, c.covered); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// @obligation AC-33
func TestAC33TheReplayGuardHoldsMarksUntilTheyRunOut(t *testing.T) {
	dir := t.TempDir()
	first := &NonceFiles{Dir: dir}
	key := replayKey(contract.LocationRequest{Nonce: "n", Location: place}, staging)
	if taken, err := first.Take(key, now.Add(time.Minute), now); !taken || err != nil {
		t.Fatalf("first take: %v %v", taken, err)
	}
	second := &NonceFiles{Dir: dir}
	if taken, err := second.Take(key, now.Add(time.Minute), now); taken || err != nil {
		t.Fatalf("a mark on disk was taken again: %v %v", taken, err)
	}
	if other := replayKey(contract.LocationRequest{Nonce: "n", Location: place}, qa); other == key {
		t.Fatal("two places share one replay mark")
	}
	if taken, err := second.Take(key, now.Add(3*time.Minute), now.Add(2*time.Minute)); !taken || err != nil {
		t.Fatalf("a mark that ran out was not replaced: %v %v", taken, err)
	}
	marksAreDigests(t, dir)
}

// @obligation AC-33
func TestAC33AReleasedMarkFreesTheRequestAndABadMarkIsNeverAFile(t *testing.T) {
	second := &NonceFiles{Dir: t.TempDir()}
	key := replayKey(contract.LocationRequest{Nonce: "n", Location: place}, staging)
	if taken, err := second.Take(key, now.Add(time.Minute), now); !taken || err != nil {
		t.Fatalf("first take: %v %v", taken, err)
	}
	if err := second.Release(key); err != nil {
		t.Fatal(err)
	}
	if err := second.Release(key); err != nil {
		t.Fatalf("releasing a gone mark: %v", err)
	}
	if _, err := second.Take("../escape", now, now); err == nil {
		t.Fatal("a key that is not a digest became a file name")
	}
	if err := second.Release("../escape"); err == nil {
		t.Fatal("a key that is not a digest was released")
	}
	blocked := &NonceFiles{Dir: "/dev/null/none"}
	if _, err := blocked.Take(key, now, now); err == nil {
		t.Fatal("an unwritable folder took a mark")
	}
}

// marksAreDigests checks that every replay mark file is named by a digest, so no nonce is written in clear.
func marksAreDigests(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(dir, nonceFolder))
	for _, entry := range entries {
		if len(entry.Name()) != 64 {
			t.Fatalf("a mark is not named by a digest: %s", entry.Name())
		}
	}
}

// @obligation AC-33
func TestAC33ARequestLivesAtMostFiveMinutesWithFiveSecondsOfSkew(t *testing.T) {
	at := func(issued, expires time.Duration) contract.LocationRequest {
		return contract.LocationRequest{
			IssuedAt:  contract.UtcTime(now.Add(issued).Format(time.RFC3339)),
			ExpiresAt: contract.UtcTime(now.Add(expires).Format(time.RFC3339)),
		}
	}
	for _, c := range []struct {
		doc  contract.LocationRequest
		want bool
	}{
		{at(0, 300*time.Second), true},
		{at(0, 301*time.Second), false},
		{at(-305*time.Second, -5*time.Second), true},
		{at(-306*time.Second, -6*time.Second), false},
		{at(5*time.Second, 10*time.Second), true},
		{at(6*time.Second, 10*time.Second), false},
		{at(10*time.Second, 0), false},
		{contract.LocationRequest{IssuedAt: "soon", ExpiresAt: "later"}, false},
	} {
		if got := inWindow(c.doc, now); got != c.want {
			t.Errorf("%+v: got %v, want %v", c.doc, got, c.want)
		}
	}
	if !expiry(contract.LocationRequest{ExpiresAt: "never"}).IsZero() {
		t.Fatal("a bad expiry gave a time")
	}
}

// brokenNonces fails every take.
type brokenNonces struct{}

func (brokenNonces) Take(string, time.Time, time.Time) (bool, error) {
	return false, errors.New("disk full")
}
func (brokenNonces) Release(string) error { return nil }

// closedCase is a gate missing a part, and what it answers.
type closedCase struct {
	o      Options
	status int
	code   string
}

// closedCases are gates with no signers, no replay guard, a broken replay guard, no driver and a policy that does not
// read.
func closedCases(t *testing.T, w world) []closedCase {
	t.Helper()
	return []closedCase{
		{
			Options{Driver: &fakeDriver{}, Nonces: brokenNonces{}, Now: clockNow},
			http.StatusForbidden,
			chain.CodeSignerNotTrusted,
		},
		{
			Options{Signers: w.signers, Driver: &fakeDriver{}, Now: clockNow},
			http.StatusInternalServerError,
			chain.CodeStateNotWritable,
		},
		{
			Options{Signers: w.signers, Driver: &fakeDriver{}, Nonces: brokenNonces{}, Now: clockNow},
			http.StatusInternalServerError, chain.CodeStateNotWritable,
		},
		{
			Options{Signers: w.signers, Nonces: &NonceFiles{Dir: t.TempDir()}, Now: clockNow},
			http.StatusBadGateway,
			chain.CodeLocationDriverFailed,
		},
		{Options{Signers: func(context.Context, []byte, dsse.PayloadType) (seams.SignedBy, error) {
			return seams.SignedBy{}, errors.New("the policy file does not read")
		}, Now: clockNow}, http.StatusInternalServerError, chain.CodeStateNotWritable},
	}
}

// @obligation AC-33
func TestAC33TheGateFailsClosedWithoutItsParts(t *testing.T) {
	w := newWorld(t)
	doc := only(request(nonce(0)), staging)
	limiter := func() *chain.Limiter {
		return &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}}
	}
	for i, c := range closedCases(t, w) {
		c.o.Limiter = limiter()
		mux := http.NewServeMux()
		mux.Handle(chain.LocationEnvironmentPattern, NewAttachHandler(c.o))
		r := rig{mux: mux}
		if got := r.send(t, attachPath+staging, w.bundle(t, person, doc)); got.status != c.status || got.code != c.code {
			t.Errorf("case %d: got %d %q, want %d %q", i, got.status, got.code, c.status, c.code)
		}
	}
}

// @obligation AC-33
func TestAC33ABodyOverTheLimitIsRefusedBeforeItIsRead(t *testing.T) {
	w := newWorld(t)
	r := newRig(t, w, nil)
	r.send(t, locations+place, make([]byte, chain.LocationMaxBody+1)).
		is(t, http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge)
	o := Options{Signers: w.signers, Driver: &fakeDriver{}}
	if h := NewCreateHandler(o); h == nil {
		t.Fatal("no handler with the default clock and limiter")
	}
	if (clock{now: clockNow}).Sleep(context.Background(), time.Hour) != nil {
		t.Fatal("the limiter clock slept")
	}
}

// failingWriter refuses every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// @obligation AC-33
func TestAC33AnAuditLogThatCannotBeWrittenNeverUndoesTheCall(t *testing.T) {
	w := newWorld(t)
	driver := &fakeDriver{}
	o := Options{
		Signers: w.signers, Driver: driver, Nonces: &NonceFiles{Dir: t.TempDir()}, Audit: &AuditLog{W: failingWriter{}},
		Now: clockNow, Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}},
	}
	mux := http.NewServeMux()
	mux.Handle(chain.LocationPattern, NewCreateHandler(o))
	rig{mux: mux}.send(t, locations+place, w.bundle(t, person, request(nonce(0)))).is(t, http.StatusCreated, "")
	if err := o.Audit.Record(AuditRecord{At: now}); err == nil {
		t.Fatal("a failed audit write gave no error")
	}
	if len(driver.locations) != 1 || driver.locations[0].Tags[TagLocation] != place ||
		driver.locations[0].Account != "123456789012" || driver.locations[0].Region != "eu-west-1" {
		t.Fatalf("the driver got %+v", driver.locations)
	}
	if got := answerOf(place, "", nil); len(got.Resources) != 1 || got.Resources[0] != (Resource{KindLocation, place}) {
		t.Fatalf("a create answer is %+v", got)
	}
	_ = drivers.EnvironmentRef{}
}
