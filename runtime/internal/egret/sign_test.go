package egret

import (
	"strconv"
	"testing"
	"time"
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
	key := newKey(t)
	now := time.Unix(2000, 0)
	body := []byte(`{"environment":"production"}`)
	sig, err := SignRequest(key, "POST", "/connector/sync", body, now, "n1")
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	guard := NewNonceGuard()
	if err := VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err != nil {
		t.Fatalf("a good request was refused: %v", err)
	}
}

func TestAc2RefusesAWrongKey(t *testing.T) {
	key, other := newKey(t), newKey(t)
	now := time.Unix(2000, 0)
	body := []byte("x")
	sig, _ := SignRequest(key, "POST", "/p", body, now, "n1")
	if err := VerifyRequest(&other.PublicKey, sig, body, now, nil); err == nil {
		t.Fatalf("a wrong key verified")
	}
}

func TestAc2RefusesAClockMoreThanSixtySecondsOff(t *testing.T) {
	key := newKey(t)
	issued := time.Unix(2000, 0)
	body := []byte("x")
	sig, _ := SignRequest(key, "POST", "/p", body, issued, "n1")
	late := issued.Add(61 * time.Second)
	if err := VerifyRequest(&key.PublicKey, sig, body, late, nil); err == nil {
		t.Fatalf("a request more than sixty seconds old verified")
	}
	early := issued.Add(-61 * time.Second)
	if err := VerifyRequest(&key.PublicKey, sig, body, early, nil); err == nil {
		t.Fatalf("a request more than sixty seconds ahead verified")
	}
}

func TestAc2RefusesARepeatedNonce(t *testing.T) {
	key := newKey(t)
	now := time.Unix(2000, 0)
	body := []byte("x")
	sig, _ := SignRequest(key, "POST", "/p", body, now, "n1")
	guard := NewNonceGuard()
	if err := VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err != nil {
		t.Fatalf("the first use was refused: %v", err)
	}
	if err := VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err == nil {
		t.Fatalf("a replayed one-time number verified")
	}
}

func TestAc2RefusesATamperedBody(t *testing.T) {
	key := newKey(t)
	now := time.Unix(2000, 0)
	sig, _ := SignRequest(key, "POST", "/p", []byte("original"), now, "n1")
	if err := VerifyRequest(&key.PublicKey, sig, []byte("tampered"), now, nil); err == nil {
		t.Fatalf("a tampered body verified")
	}
}

func TestVerifyRequestRefusesBadSignatureEncoding(t *testing.T) {
	key := newKey(t)
	now := time.Unix(2000, 0)
	sig, _ := SignRequest(key, "POST", "/p", []byte("x"), now, "n1")
	sig.Value = "not base64 %%%"
	if err := VerifyRequest(&key.PublicKey, sig, []byte("x"), now, nil); err == nil {
		t.Fatalf("a bad signature encoding verified")
	}
}
