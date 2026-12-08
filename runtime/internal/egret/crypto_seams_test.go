package egret

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

var errJob = errors.New("the job is down")

// breakJobs makes the suite loader and every job this package calls fail until the test ends.
func breakJobs(t *testing.T) {
	t.Helper()
	load, dig, sign, keys, mac := loadSuite, digest, signRequest, newSigningKey, macOf
	loadSuite = func() (*suite.Suite, error) { return nil, errJob }
	digest = func([]byte) ([]byte, error) { return nil, errJob }
	signRequest = func(cryptojob.PrivateKey, []byte) (cryptojob.Signature, error) {
		return cryptojob.Signature{}, errJob
	}
	newSigningKey = func(suite.Job, string, string, io.Reader) (cryptojob.PrivateKey, []byte, error) {
		return nil, nil, errJob
	}
	macOf = func(cryptojob.SecretKey, []byte) ([]byte, error) { return nil, errJob }
	t.Cleanup(func() { loadSuite, digest, signRequest, newSigningKey, macOf = load, dig, sign, keys, mac })
}

// useSuite makes the suite loader give s until the test ends.
func useSuite(t *testing.T, s *suite.Suite) {
	t.Helper()
	load := loadSuite
	loadSuite = func() (*suite.Suite, error) { return s, nil }
	t.Cleanup(func() { loadSuite = load })
}

func shippedSuite(t *testing.T) suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	return *s
}

// @obligation AC-71
// TestAC71AJobThatCannotRunRefusesInsteadOfSigning proves that when the suite does not load or a job cannot run, the
// Egret module refuses: no suite is spoken, no request, enrolment proof, server key or sync call is made, and a
// request is refused below the floor.
func TestAC71AJobThatCannotRunRefusesInsteadOfSigning(t *testing.T) {
	key := requestKey(t)
	now := time.Unix(2000, 0)
	sig, errSign := SignRequest(key, Suite(), "POST", "/p", []byte("x"), now, "n")
	enrol, errEnrol := NewEnrolment("c", newKey(t).Public())
	signer, errSigner := ServerSigner(key)
	if err := errors.Join(errSign, errEnrol, errSigner); err != nil {
		t.Fatal(err)
	}
	encoded, _ := MarshalKey(newKey(t))
	breakJobs(t)
	if Suite() != "" {
		t.Fatal("a suite was spoken with no suite loaded")
	}
	_, err := SignRequest(key, "2026.12", "POST", "/p", []byte("x"), now, "n")
	mustRefuse(t, err, "a request was signed with no digest job")
	if _, err := VerifyRequest(keysOf(key.Public()), sig, []byte("x"), now, nil); !errors.Is(err,
		cryptojob.ErrBelowFloor) {
		t.Fatalf("got %v with no suite, want refused below the floor", err)
	}
	_, err = signer.Sign(dsse.PayloadTypeC9SyncCall, []byte("{}"))
	mustRefuse(t, err, "a sync call was signed with no signing job")
	_, err = ServerSigner(key)
	mustRefuse(t, err, "a signer was made with no digest job")
	_, err = ServerKeyID(newKey(t).Public())
	mustRefuse(t, err, "a server key id was made with no digest job")
	_, err = Fingerprint(newKey(t).Public())
	mustRefuse(t, err, "a fingerprint was made with no digest job")
	if ServerID(State{ServerKey: encoded}) != "" {
		t.Fatal("a server id was made with no digest job")
	}
	enrolmentRefusesWithNoJobs(t, key, enrol)
}

// enrolmentRefusesWithNoJobs is the enrolment half of the broken-jobs test; the jobs are already broken.
func enrolmentRefusesWithNoJobs(t *testing.T, key cryptojob.PrivateKey, enrol *Enrolment) {
	t.Helper()
	_, err := NewEnrolment("c", newKey(t).Public())
	mustRefuse(t, err, "an enrolment was made with no key job")
	_, err = NewEnrolmentWithKey(key, "c", newKey(t).Public())
	mustRefuse(t, err, "an enrolment was made with no digest job")
	_, err = enrol.ProvedRequest([]byte("secret"))
	mustRefuse(t, err, "an enrolment proof was made with no mac job")
	_, err = requestOf(enrol, []byte("secret"))
	mustRefuse(t, err, "an enrol request was made with no mac job")
	cfg := serveConfig{
		parts:    Parts{Enrol: func(context.Context, *http.Client, EnrolRequest) error { return nil }},
		proofKey: []byte("secret"),
	}
	_, err = enrolOnce(context.Background(), State{}, enrol, cfg)
	mustRefuse(t, err, "an enrolment was sent with no mac job")
	_, err = egretClient("")
	mustRefuse(t, err, "an Egret client was made with no suite")
	_, _, err = loadOrMakeKey(State{})
	mustRefuse(t, err, "a server key was made with no key job")
}

// @obligation AC-71
// TestAC71AgreementGivesTheOlderVersionAndTheSuiteKeyExchange proves agreement gives the sender's version when it is
// older than this server's and at or above its floor, and that an Egret client is refused when the suite names a
// key exchange the transit job does not know.
func TestAC71AgreementGivesTheOlderVersionAndTheSuiteKeyExchange(t *testing.T) {
	newer := shippedSuite(t)
	newer.Version = suite.Version{Year: 2027, Month: 3}
	useSuite(t, &newer)
	if agreed, err := agreeFor(suite.JobSignRequest, "2026.12"); err != nil || agreed.String() != "2026.12" {
		t.Fatalf("got %v, %v, want the older 2026.12", agreed, err)
	}
	odd := shippedSuite(t)
	odd.Transit.KeyExchange = "none"
	useSuite(t, &odd)
	_, err := egretClient("")
	mustRefuse(t, err, "an Egret client was made over a key exchange the transit job does not know")
}

// @obligation AC-66
// TestAC66EgretSiteEdgesRefuse proves the edges of the Egret-module sites: a server key that is not an ECDSA P-256
// key makes no client, a saved key that does not read stops the connector, a public key that does not encode has no
// key entry, and an executor with no image key refuses verify-image.
func TestAC66EgretSiteEdgesRefuse(t *testing.T) {
	lattice, _, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "g1", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewClient("https://egret.example", lattice, fixedClock{}, nil, nonceSource())
	mustRefuse(t, err, "a client was made over an ML-DSA key")
	_, _, err = loadOrMakeKey(State{ServerKey: "!!"})
	mustRefuse(t, err, "a saved key that does not read was used")
	path := filepath.Join(t.TempDir(), "state.json")
	if err := NewFileStore(path).Save(State{ServerKey: "!!"}); err != nil {
		t.Fatal(err)
	}
	_, err = buildConnector(context.Background(), serveConfig{statePath: path}, fixedClock{})
	mustRefuse(t, err, "a connector was built over a saved key that does not read")
	_, err = buildConnector(context.Background(), serveConfig{statePath: t.TempDir()}, fixedClock{})
	mustRefuse(t, err, "a connector was built over a state that does not load")
	_, err = ServerKey("not a key")
	mustRefuse(t, err, "a key entry was made over a key that does not encode")
	_, err = MarshalKey("not a key")
	mustRefuse(t, err, "a key that does not encode was marshalled")
	_, err = SignDocument(mustSigner(t), dsse.PayloadTypeC9SyncCall, make(chan int))
	mustRefuse(t, err, "a document that does not encode was signed")
	if (Executor{}).verifyImage(DesiredState{}) {
		t.Fatal("an image was verified with no image key")
	}
	if (EnrolRequest{Code: "c", PublicKey: "AAAA", Suite: "2026.12", Environment: "Prod"}).Valid() == nil {
		t.Fatal("an environment that is not a name was valid")
	}
	if got := (serveConfig{}).withIdentity(EnrolRequest{Code: "c"}); got.ServerOrigin != "" {
		t.Fatalf("got %+v with no environment, want no identity", got)
	}
}

// @obligation AC-66
// TestAC66ASyncCallOnAnotherContractVersionIsRefused proves Egret's side refuses a sync call that verifies under the
// server key but names another contract version, and that a connector whose signing job cannot run sends nothing.
func TestAC66ASyncCallOnAnotherContractVersionIsRefused(t *testing.T) {
	key := newKey(t)
	signer, _ := ServerSigner(jobKey(key))
	now := time.Unix(1_800_000_000, 0)
	body := SyncBody{Observed: okReport(), ContractVersion: "0.0.1", Freshness: NewFreshness(now, syncLifetime, 1)}
	raw, err := SignDocument(signer, dsse.PayloadTypeC9SyncCall, body)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := ServerKey(key.Public())
	if _, _, err := VerifySyncCall(server, raw, "e", Ledger{}, now); !errors.Is(err, ErrContractVersion) {
		t.Fatalf("got %v, want contract-version", err)
	}
	client, _ := NewClient("https://egret.example", jobKey(key), fixedClock{now: now}, &http.Client{
		Transport: &recordingTransport{},
	}, nonceSource())
	conn := NewConnector(client, &MemoryStore{}, fixedClock{now: now}, nil, noSpread())
	breakJobs(t)
	_, _, err = conn.Sync(context.Background(), okReport())
	mustRefuse(t, err, "a sync call was sent with no signing job")
}

// @obligation AC-66
// TestAC66RepliesCarryLicencesAsEnvelopes proves a reply writes its licences as the envelope objects it holds and a
// plain document as a string, and refuses an empty licence list or a licence that is not an envelope object.
func TestAC66RepliesCarryLicencesAsEnvelopes(t *testing.T) {
	reply := Reply{Licences: []string{`{"payloadType":"x"}`}, Statement: "plain", ContractVersion: ContractVersion}
	raw, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	var back Reply
	if err := json.Unmarshal(raw, &back); err != nil || len(back.Licences) != 1 || back.Statement != "plain" {
		t.Fatalf("got %+v, %v from %s, want the licence and the statement back", back, err, raw)
	}
	for _, bad := range []string{`{"licences":[]}`, `{"licences":["text"]}`} {
		if err := json.Unmarshal([]byte(bad), &back); err == nil {
			t.Fatalf("%s read, want refused", bad)
		}
	}
	if string(envelopeOrNull("not json")) != "null" {
		t.Fatal("a held document that is not JSON was sent")
	}
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errJob }

// @obligation AC-66
// TestAC66AReplyThatDoesNotArriveIsAnError proves a sync whose reply body breaks off is an error, and a refused request
// names the crypto job's reason.
func TestAC66AReplyThatDoesNotArriveIsAnError(t *testing.T) {
	_, err := readReply(&http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(brokenBody{})})
	mustRefuse(t, err, "a reply that broke off was read")
	key := requestKey(t)
	now := time.Unix(2000, 0)
	sig, _ := SignRequest(key, Suite(), "POST", "/p", nil, now, "n")
	sig.Suite = "2027.03"
	_, err = VerifyRequest(keysOf(key.Public()), sig, nil, now, nil)
	if err == nil || err.Error() == ErrRefused.Error() {
		t.Fatalf("got %v, want the crypto job's sentence", err)
	}
}

func mustSigner(t *testing.T) dsse.Signer {
	t.Helper()
	signer, err := ServerSigner(requestKey(t))
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// mustRefuse fails the test when err is nil, naming what was wrongly accepted.
func mustRefuse(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: it was accepted, want it refused", what)
	}
}
