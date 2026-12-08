package egret

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// @obligation AC-8
// AC-8: a non-HTTPS address is refused: the connector is outbound over HTTPS alone.
func TestAc8RefusesANonHTTPSAddress(t *testing.T) {
	key := newKey(t)
	clock := fixedClock{now: time.Unix(1000, 0)}
	nonce := func() string { return "n" }
	if _, err := NewClient("http://egret.example", jobKey(key), clock, http.DefaultClient, nonce); err == nil {
		t.Fatalf("a non-HTTPS address was accepted")
	}
	if _, err := NewClient("https://egret.example", jobKey(key), clock, http.DefaultClient, nonce); err != nil {
		t.Fatalf("an HTTPS address was refused: %v", err)
	}
}

// @obligation AC-2
// AC-2: every outbound call carries its signed body, the idempotency key, the contract version and the User-Agent, and
// no detached signature header: the sync call is a DSSE envelope.
func TestAc2PostCarriesHeadersAndSignature(t *testing.T) {
	key := newKey(t)
	var seen http.Header
	var body []byte
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Retry-After", "7")
		_, _ = w.Write([]byte(`{"interval_seconds":30,"contract_version":"1"}`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, jobKey(key), fixedClock{now: time.Unix(1000, 0)}, server.Client(), nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	call := Call{IdempotencyKey: "idem-1", ContractVersion: ContractVersion, Body: []byte(`{"environment":"p"}`)}
	reply, err := client.Post(context.Background(), call, "/connector/sync")
	if err != nil {
		t.Fatalf("posting: %v", err)
	}
	if seen.Get(headerIdempotency) != "idem-1" || seen.Get(headerContract) != ContractVersion {
		t.Fatalf("the call did not carry the idempotency key or contract version: %v", seen)
	}
	if seen.Get(headerUserAgent) != userAgent || seen.Get("Baori-Signature") != "" ||
		string(body) != string(call.Body) {
		t.Fatalf("the call did not carry the User-Agent and its body alone: %v", seen)
	}
	if reply.RetryAfter != 7 || reply.IntervalSeconds != 30 {
		t.Fatalf("the reply was not read: %+v", reply)
	}
}

// @obligation AC-6
// AC-6: Post refuses a call that is not valid before it reaches the network.
func TestAc6PostRefusesAnInvalidCall(t *testing.T) {
	key := newKey(t)
	clock := fixedClock{now: time.Unix(1, 0)}
	client, _ := NewClient("https://egret.example", jobKey(key), clock, http.DefaultClient, nonceSource())
	if _, err := client.Post(context.Background(), Call{}, "/p"); err == nil {
		t.Fatalf("an invalid call reached the network")
	}
}

func TestPostRefusesABadReplyBody(t *testing.T) {
	key := newKey(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, jobKey(key), fixedClock{now: time.Unix(1, 0)}, server.Client(), nonceSource())
	call := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("{}")}
	if _, err := client.Post(context.Background(), call, "/p"); err == nil {
		t.Fatalf("a bad reply body was read as a reply")
	}
}

func TestReplyStatus(t *testing.T) {
	key := newKey(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, jobKey(key), fixedClock{now: time.Unix(1, 0)}, server.Client(), nonceSource())
	call := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("{}")}
	reply, err := client.Post(context.Background(), call, "/p")
	if err != nil || reply.Status() != http.StatusTeapot {
		t.Fatalf("the reply status was not read: %d %v", reply.Status(), err)
	}
}

func TestRetryAfterReadsOnlyAPositiveInteger(t *testing.T) {
	for header, want := range map[string]int{"": 0, "-3": 0, "soon": 0, "12": 12} {
		if got := retryAfter(header); got != want {
			t.Fatalf("retryAfter(%q) = %d, want %d", header, got, want)
		}
	}
}

func nonceSource() func() string {
	n := 0
	return func() string {
		n++
		return "n" + strconv.Itoa(n)
	}
}

// @obligation AC-12
// TestReplyContractVersionMismatchRefused proves a sync reply on another contract version, or naming none, is refused
// with the contract-version code and gives back no documents to apply, a reply whose documents are not strings is
// refused, and a reply on this version carries its signed documents through: an envelope object as its exact text, and
// a string as its text, so a compact JWS reaches verification and is refused there.
func TestReplyContractVersionMismatchRefused(t *testing.T) {
	bodies := []string{
		`{"interval_seconds":30,"statement":"a.b.c","key_rotation":"d.e.f","contract_version":"2"}`,
		`{"interval_seconds":30,"statement":"a.b.c"}`,
		`{"statement":7,"contract_version":"1"}`,
		`{"interval_seconds":30,"statement":"a.b.c","key_rotation":{"payloadType":"x"},"contract_version":"1"}`,
	}
	n := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(bodies[n]))
		n++
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, requestKey(t), fixedClock{now: time.Unix(1, 0)}, server.Client(), nonceSource())
	call := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("{}")}
	for i := 0; i < 2; i++ {
		reply, err := client.Post(context.Background(), call, "/connector/sync")
		if !errors.Is(err, ErrContractVersion) || err.Error() != "contract-version" || reply.Statement != "" {
			t.Fatalf("reply %d on another contract version was not refused: %+v %v", i, reply, err)
		}
	}
	if _, err := client.Post(context.Background(), call, "/connector/sync"); !errors.Is(err, ErrRefused) {
		t.Fatalf("a reply whose document is not a string was read: %v", err)
	}
	reply, err := client.Post(context.Background(), call, "/connector/sync")
	if err != nil || reply.Statement != tokenABC || reply.KeyRotation != `{"payloadType":"x"}` {
		t.Fatalf("a reply on this version did not carry its documents: %+v %v", reply, err)
	}
}

// @obligation AC-48
// AC-48: a connector still sending JWS to an Egret that accepts DSSE alone is refused with jws-refused: the sync
// backs off with that named refusal, never reads as delivered, and its sentence tells the operator to update the
// connector. An Egret stand-in still sending JWS documents is refused the same way by the connector, and Egret's side
// of the sync call refuses a JWS body.
func TestOldPeerIsToldToUpdate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"jws-refused"}`))
	}))
	defer server.Close()
	clock := fixedClock{now: time.Unix(1_800_000_000, 0)}
	client, _ := NewClient(server.URL, requestKey(t), clock, server.Client(), nonceSource())
	conn := NewConnector(client, &MemoryStore{}, clock, nil, nil)
	_, wait, err := conn.Sync(context.Background(), ObservedState{Environment: envProduction})
	if codeOf(err) != string(dsse.CodeJWSRefused) || conn.Outcome() != OutcomeBackoff || wait <= 0 {
		t.Fatalf("got %v, outcome %d, wait %s, want jws-refused backed off", err, conn.Outcome(), wait)
	}
	var refusal Refusal
	if !errors.As(err, &refusal) || !strings.Contains(refusal.Sentence(), "update the connector") {
		t.Fatalf("got %q, want a sentence telling the operator to update the connector", refusal.Sentence())
	}
	if !conn.LastSeen().IsZero() {
		t.Fatal("a refused sync counted as seen")
	}
	pinned := pinnedOf(newKey(t), newKey(t), kidEgret1)
	if _, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, compactJWS(), clock.now, nil); codeOf(err) !=
		string(dsse.CodeJWSRefused) {
		t.Fatalf("got %v for a JWS desired state, want jws-refused", err)
	}
	server2, _ := ServerKey(newKey(t).Public())
	if _, _, err := VerifySyncCall(server2, []byte(compactJWS()), "e", Ledger{}, clock.now); codeOf(err) !=
		string(dsse.CodeJWSRefused) {
		t.Fatalf("got %v for a JWS sync call, want jws-refused", err)
	}
}

// @obligation UE-14
// AC-18: a sync reply carrying any field the trimmed C9 removed (desired state, the trusted root, a release or
// approval bundle, calls or a permission snapshot), even as null, is refused whole with c9-field-refused through Post,
// so nothing in it is applied and the refusal is counted; a reply of statement and key_rotation alone reads and writes
// back the same.
func TestUE14AReplyWithARemovedFieldIsRefused(t *testing.T) {
	removed := []string{"desired", "trusted_root", "release_bundle", "approval_bundle", "calls", "snapshot"}
	n := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"interval_seconds":30,"contract_version":"1","` + removed[n] + `":null}`))
		n++
	}))
	defer server.Close()
	client, err := NewClient(server.URL, requestKey(t), fixedClock{now: time.Unix(1000, 0)}, server.Client(),
		nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	call := Call{IdempotencyKey: "idem-removed", ContractVersion: ContractVersion, Body: []byte(`{}`)}
	for _, field := range removed {
		reply, err := client.Post(context.Background(), call, "/connector/sync")
		if !errors.Is(err, ErrFieldRefused) || reply.Statement != "" || reply.Status() != http.StatusOK {
			t.Fatalf("%s: got %+v %v, want c9-field-refused", field, reply, err)
		}
	}
	if !strings.Contains(ErrFieldRefused.Sentence(), "update Egret") {
		t.Fatalf("got %q, want a sentence that says the fix", ErrFieldRefused.Sentence())
	}
	trimmedRoundTrip(t)
}

// trimmedRoundTrip proves a reply of statement and key_rotation alone writes and reads back the same, and a reply that
// is not an object or has a mistyped field does not read.
func trimmedRoundTrip(t *testing.T) {
	t.Helper()
	written, err := Reply{ContractVersion: ContractVersion, Statement: tokenABC, KeyRotation: "{}"}.MarshalJSON()
	if err != nil || strings.Contains(string(written), "desired") {
		t.Fatalf("got %s %v, want only the statement and key_rotation written", written, err)
	}
	var back Reply
	if err := back.UnmarshalJSON(written); err != nil || back.Statement != tokenABC || back.KeyRotation != "{}" {
		t.Fatalf("got %+v %v, want the reply read back", back, err)
	}
	if err := back.UnmarshalJSON([]byte(`[1]`)); err == nil {
		t.Fatal("a reply that is not an object was read")
	}
	if err := back.UnmarshalJSON([]byte(`{"interval_seconds":"x"}`)); err == nil {
		t.Fatal("a reply with a mistyped field was read")
	}
}
