package main

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
)

// @obligation AC-20
// TestAC20StandInDocumentsCarryBothLocks proves every document the stand-in Egret signs carries an ECDSA P-256 and an
// ML-DSA-65 signature, the ECDSA one under the pinned key id and the ML-DSA one under its own key id.
func TestAC20StandInDocumentsCarryBothLocks(t *testing.T) {
	docs, _ := standInDocuments(t)
	reply, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	signer, ok := docs.signer.(lockSigner)
	if !ok {
		t.Fatal("the stand-in does not sign with two locks")
	}
	for _, raw := range []string{reply.Statement, reply.KeyRotation} {
		var env twolock.Envelope
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			t.Fatal(err)
		}
		if len(env.Signatures) != 2 || env.Signatures[0].KeyID != pinnedKid {
			t.Fatalf("signatures %v, want the pinned ECDSA lock and the ML-DSA lock", env.Signatures)
		}
		pq := signer.keys.Keys[1]
		if pq.Algorithm() != cryptojob.AlgMLDSA65 || env.Signatures[1].KeyID != string(pq.ID()) {
			t.Fatalf("the second lock names %s", env.Signatures[1].KeyID)
		}
		keys := twolock.Keys{}
		for _, k := range signer.keys.Keys {
			public := k.Public()
			if k.Algorithm() == cryptojob.AlgECDSAP256 {
				public.ID = pinnedKid
			}
			keys[public.ID] = public
		}
		if _, generation, err := twolock.OpenEnvelope(keys, []byte(raw), env.PayloadType, docs.now()); err != nil ||
			generation != pinnedKid {
			t.Fatalf("the two-lock rule gave %q %v", generation, err)
		}
	}
	if _, err := signer.Sign("", nil); err == nil {
		t.Fatal("signed with no payload type")
	}
	if _, err := lockSignerOf(nil, pinnedKid); err == nil {
		t.Fatal("a missing key made a signer")
	}
}
