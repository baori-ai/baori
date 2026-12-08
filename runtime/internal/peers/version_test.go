package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// inboundWith sends one signed call straight to the callee and gives the status the callee answered with. A change
// edits the signature after it was signed, as a hand in transit would.
func inboundWith(t *testing.T, p *pair, suiteVersion string, change func(*egret.Signature)) int {
	t.Helper()
	body := []byte(`{}`)
	sig, err := egret.SignRequest(p.caller.Key, suiteVersion, http.MethodPost, target(calleeEnv, refundEntry), body,
		clock(), "n-"+suiteVersion)
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(&sig)
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, Prefix+refundEntry,
		bytes.NewReader(body))
	request.SetPathValue("entry", refundEntry)
	request.Header = http.Header{EnvironmentHeader: {callerEnv}, door.IdempotencyKey: {"k-" + suiteVersion}}
	writeSignature(request.Header, sig)
	answered := httptest.NewRecorder()
	p.callee.ServeHTTP(answered, request)
	return answered.Code
}

// @obligation AC-39
func TestAC39ACallCarriesTheSuiteAndTheReplyAgreesOnIt(t *testing.T) {
	var seen egret.Signature
	var honest *pair
	honest = fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		seen, _ = readSignature(r.Header)
		r.SetPathValue("entry", refundEntry)
		honest.callee.ServeHTTP(w, r)
	})
	reply, err := honest.call(t, "k-39")
	if err != nil || !reply.Accepted() {
		t.Fatalf("a call on the same suite gave %d, %v", reply.Status, err)
	}
	if seen.Suite == "" || seen.Suite != egret.Suite() {
		t.Fatalf("the call carried suite %q, want %q", seen.Suite, egret.Suite())
	}
}

// @obligation AC-40
func TestAC40ACallFromANewerServerIsTakenOnTheOlderVersion(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	if got := inboundWith(t, p, "2099.1", nil); got != http.StatusAccepted {
		t.Fatalf("a newer sender gave %d, want the call taken", got)
	}
	if front.reached.Load() != 1 {
		t.Fatalf("the call reached the front door %d times", front.reached.Load())
	}
}

// @obligation AC-41
func TestAC41ABelowFloorOrMissingSuiteIsRefusedAndLoggedOnBothSides(t *testing.T) {
	var calleeLog bytes.Buffer
	front := &counting{}
	p := newPair(t, front, slog.New(slog.NewTextHandler(&calleeLog, nil)))
	for _, old := range []string{"2000.1", ""} {
		if got := inboundWith(t, p, old, nil); got != http.StatusUnauthorized {
			t.Fatalf("suite %q gave %d, want 401", old, got)
		}
	}
	if front.reached.Load() != 0 || !strings.Contains(calleeLog.String(), "update the older server") {
		t.Fatalf("callee side: reached %d, log %q", front.reached.Load(), calleeLog.String())
	}
	var callerLog bytes.Buffer
	var stale *pair
	stale = fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		sig, _ := readSignature(r.Header)
		signed, _ := egret.SignRequest(stale.callee.Signer, "2000.1", replyMethod(http.StatusOK), sig.Path, []byte(`{}`),
			clock(), sig.Nonce)
		writeSignature(w.Header(), signed)
		_, _ = w.Write([]byte(`{}`))
	})
	stale.caller.Logger = slog.New(slog.NewTextHandler(&callerLog, nil))
	if _, err := stale.call(t, "k-41"); !errors.Is(err, ErrBadReply) || !errors.Is(err, cryptojob.ErrBelowFloor) {
		t.Fatalf("a reply on an old suite gave %v", err)
	}
	if !strings.Contains(callerLog.String(), "update the older server") {
		t.Fatalf("caller side log: %q", callerLog.String())
	}
}

// @obligation AC-42
// TestAC42ChangingTheSuiteInTransitBreaksTheSignature signs on an older suite that is still at the floor, then claims
// the newest: only the signature can tell.
func TestAC42ChangingTheSuiteInTransitBreaksTheSignature(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	older := "2026.12"
	if got := inboundWith(t, p, older, func(s *egret.Signature) { s.Suite = "2099.1" }); got != http.StatusUnauthorized {
		t.Fatalf("a request whose suite was changed in transit gave %d", got)
	}
	if front.reached.Load() != 0 {
		t.Fatal("a changed request reached the front door")
	}
	var tampered *pair
	tampered = fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		sig, _ := readSignature(r.Header)
		signed, _ := egret.SignRequest(tampered.callee.Signer, older, replyMethod(http.StatusOK), sig.Path, []byte(`{}`),
			clock(), sig.Nonce)
		signed.Suite = "2099.1"
		writeSignature(w.Header(), signed)
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := tampered.call(t, "k-42"); !errors.Is(err, ErrBadReply) {
		t.Fatalf("a reply whose suite was changed gave %v", err)
	}
}

// @obligation AC-43
func TestAC43TheWireCarriesNoFloorSoTheReceiverUsesItsOwn(t *testing.T) {
	typ := reflect.TypeOf(egret.Signature{})
	for i := range typ.NumField() {
		field := typ.Field(i)
		if strings.Contains(strings.ToLower(field.Name+field.Tag.Get("json")), "floor") {
			t.Fatalf("the signature carries %s, a floor the receiver could be tempted to read", field.Name)
		}
	}
	p := newPair(t, &counting{}, quiet())
	sig, _ := egret.SignRequest(p.caller.Key, "2000.1", http.MethodPost, "x", nil, clock(), "n")
	raw, _ := json.Marshal(sig)
	if bytes.Contains(bytes.ToLower(raw), []byte("floor")) {
		t.Fatalf("a signed request names a floor: %s", raw)
	}
	if got := inboundWith(t, p, "2000.1", nil); got != http.StatusUnauthorized {
		t.Fatalf("a sender below this server's own floor gave %d", got)
	}
}
