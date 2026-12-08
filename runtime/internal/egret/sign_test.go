package egret

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// @obligation AC-18
// AC-18: the seen one-time-number set stays bounded and evicts entries older than the sixty-second clock tolerance,
// while a number still inside the window is still refused as a replay.
func TestAc18NonceSetIsBoundedAndEvicts(t *testing.T) {
	guard := NewNonceGuard()
	base := time.Unix(1000, 0)
	if guard.Seen("a", base) {
		t.Fatalf("a fresh one-time number counted as a replay")
	}
	if !guard.Seen("a", base.Add(30*time.Second)) {
		t.Fatalf("an in-window replay was not refused")
	}
	for i := 0; i < 50; i++ {
		guard.Seen("n"+strconv.Itoa(i), base.Add(time.Duration(i)*time.Second))
	}
	guard.Seen("z", base.Add(10*time.Minute))
	if guard.size() != 1 {
		t.Fatalf("the nonce set did not evict past the tolerance: %d", guard.size())
	}
}

// @obligation AC-2
// AC-2: given an outbound request, a wrong key, a clock more than sixty seconds off, and a repeated one-time number are
// each refused, and a tampered body is refused (EC-4, EC-5, EC-6).
func TestAc2VerifiesAGoodRequest(t *testing.T) {
	key := requestKey(t)
	now := time.Unix(2000, 0)
	body := []byte(`{"environment":"production"}`)
	sig, err := SignRequest(key, Suite(), "POST", "/connector/sync", body, now, "n1")
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	guard := NewNonceGuard()
	if _, err := VerifyRequest(keysOf(key.Public()), sig, body, now, guard.Seen); err != nil {
		t.Fatalf("a good request was refused: %v", err)
	}
}

func TestAc2RefusesAWrongKey(t *testing.T) {
	key, other := requestKey(t), requestKey(t)
	now := time.Unix(2000, 0)
	body := []byte("x")
	sig, _ := SignRequest(key, Suite(), "POST", "/p", body, now, "n1")
	if _, err := VerifyRequest(keysOf(other.Public()), sig, body, now, nil); err == nil {
		t.Fatalf("a wrong key verified")
	}
}

func TestAc2RefusesAClockMoreThanSixtySecondsOff(t *testing.T) {
	key := requestKey(t)
	issued := time.Unix(2000, 0)
	body := []byte("x")
	sig, _ := SignRequest(key, Suite(), "POST", "/p", body, issued, "n1")
	late := issued.Add(61 * time.Second)
	if _, err := VerifyRequest(keysOf(key.Public()), sig, body, late, nil); err == nil {
		t.Fatalf("a request more than sixty seconds old verified")
	}
	early := issued.Add(-61 * time.Second)
	if _, err := VerifyRequest(keysOf(key.Public()), sig, body, early, nil); err == nil {
		t.Fatalf("a request more than sixty seconds ahead verified")
	}
}

func TestAc2RefusesARepeatedNonce(t *testing.T) {
	key := requestKey(t)
	now := time.Unix(2000, 0)
	body := []byte("x")
	sig, _ := SignRequest(key, Suite(), "POST", "/p", body, now, "n1")
	guard := NewNonceGuard()
	if _, err := VerifyRequest(keysOf(key.Public()), sig, body, now, guard.Seen); err != nil {
		t.Fatalf("the first use was refused: %v", err)
	}
	if _, err := VerifyRequest(keysOf(key.Public()), sig, body, now, guard.Seen); err == nil {
		t.Fatalf("a replayed one-time number verified")
	}
}

func TestAc2RefusesATamperedBody(t *testing.T) {
	key := requestKey(t)
	now := time.Unix(2000, 0)
	sig, _ := SignRequest(key, Suite(), "POST", "/p", []byte("original"), now, "n1")
	if _, err := VerifyRequest(keysOf(key.Public()), sig, []byte("tampered"), now, nil); err == nil {
		t.Fatalf("a tampered body verified")
	}
}

func TestVerifyRequestRefusesBadSignatureEncoding(t *testing.T) {
	key := requestKey(t)
	now := time.Unix(2000, 0)
	sig, _ := SignRequest(key, Suite(), "POST", "/p", []byte("x"), now, "n1")
	sig.Value = "not base64 %%%"
	if _, err := VerifyRequest(keysOf(key.Public()), sig, []byte("x"), now, nil); err == nil {
		t.Fatalf("a bad signature encoding verified")
	}
}

// @obligation AC-48
// TestVerifySyncCallChecksTheServerKeyAndFreshness proves Egret's side of a sync call: the connector's envelope
// verifies under its server key and gives the body, the same call again is document-replay, a call signed by another
// key is changed-bytes, and the ledger is unchanged by a refusal.
func TestVerifySyncCallChecksTheServerKeyAndFreshness(t *testing.T) {
	key := newKey(t)
	now := time.Unix(1_800_000_000, 0)
	rt := syncTwice(t, key, now)
	server, _ := ServerKey(key.Public())
	body, ledger, err := VerifySyncCall(server, rt.bodies[0], "e", Ledger{}, now)
	if err != nil || body.Observed.Environment != "p" || body.Sequence != 1 || body.Observed.Sequence != 1 {
		t.Fatalf("got %+v, %v, want the first sync call verified", body, err)
	}
	if _, after, err := VerifySyncCall(server, rt.bodies[0], "e", ledger, now); !errors.Is(err, ErrReplay) ||
		after.Size() != ledger.Size() {
		t.Fatalf("got %v for the same call again, want document-replay and the ledger unchanged", err)
	}
	if body, _, err := VerifySyncCall(server, rt.bodies[1], "e", ledger, now); err != nil || body.Sequence != 2 {
		t.Fatalf("got %+v, %v for the next call, want sequence 2 accepted", body, err)
	}
	other, _ := ServerKey(newKey(t).Public())
	other.ID = server.ID
	if _, _, err := VerifySyncCall(other, rt.bodies[1], "e", Ledger{}, now); codeOf(err) !=
		string(dsse.CodeChangedBytes) {
		t.Fatalf("got %v under another key, want changed-bytes", err)
	}
}

func TestServerSigningNeedsAKey(t *testing.T) {
	if _, err := ServerSigner(nil); err == nil {
		t.Fatal("a signer was made without a key")
	}
	if _, err := SignDocument(nil, dsse.PayloadTypeC9SyncCall, SyncBody{}); err == nil {
		t.Fatal("a document was signed without a signer")
	}
}

// syncTwice sends two syncs from a connector over a key and records both sync-call envelopes.
func syncTwice(t *testing.T, key *ecdsa.PrivateKey, now time.Time) *recordingTransport {
	t.Helper()
	rt := &recordingTransport{}
	client, _ := NewClient("https://egret.example", jobKey(key), fixedClock{now: now}, &http.Client{Transport: rt},
		nonceSource())
	conn := NewConnector(client, &MemoryStore{}, fixedClock{now: now}, nil, noSpread())
	for i := 0; i < 2; i++ {
		if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
			t.Fatal(err)
		}
	}
	return rt
}

// requestKey is a server request key of the jobs over a fresh ECDSA P-256 key.
func requestKey(t *testing.T) cryptojob.PrivateKey {
	t.Helper()
	return jobKey(newKey(t))
}

// jobKey adapts a test ECDSA key to a server key of the jobs.
func jobKey(key *ecdsa.PrivateKey) cryptojob.PrivateKey { return cryptojob.FromECDSA(key, "") }

// requestKeys resolves the one key a test verifies under by its key id.
type requestKeys struct{ key cryptojob.PublicKey }

func (k requestKeys) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) {
	return k.key, id == k.key.ID
}

func keysOf(public cryptojob.PublicKey) cryptojob.PublicKeys { return requestKeys{key: public} }
