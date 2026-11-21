package egret

import (
	"testing"
	"time"
)

// @obligation AC-1
// AC-1: a fresh connector makes an ECDSA P-256 key pair, sends the public key with the code, shows the two
// fingerprints, and applies no document until a person confirms them.
func TestAc1EnrolsAndGatesTrustOnBothFingerprints(t *testing.T) {
	documentKey := newKey(t)
	enrol, err := NewEnrolment("the-code", documentKey.Public())
	if err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	request, err := enrol.Request()
	if err != nil || request.Code != "the-code" || request.PublicKey == "" {
		t.Fatalf("the enrol request is wrong: %+v %v", request, err)
	}
	server, document := enrol.Fingerprints()
	pending, err := enrol.Confirm(server, "wrong")
	if err == nil || pending.Trust == Confirmed {
		t.Fatalf("a wrong document fingerprint was confirmed")
	}
	if _, err := enrol.Confirm("wrong", document); err == nil {
		t.Fatalf("a wrong server fingerprint was confirmed")
	}
	state, err := enrol.Confirm(server, document)
	if err != nil || state.Trust != Confirmed {
		t.Fatalf("both fingerprints right did not confirm: %+v %v", state, err)
	}
}

// @obligation AC-1
// AC-1: before confirmation the connector is pending and applies no document.
func TestAc1PendingConnectorAppliesNoDocument(t *testing.T) {
	var pending State
	if pending.Accepts(DesiredStream, SeqAt(time.Now())) {
		t.Fatalf("a pending connector accepted a desired-state document")
	}
	if pending.Accepts(SnapshotStream, SeqAt(time.Now())) {
		t.Fatalf("a pending connector accepted a permission snapshot")
	}
}

func TestEnrolKeyIsP256(t *testing.T) {
	enrol, err := NewEnrolment("c", newKey(t).Public())
	if err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	if enrol.Key().Curve.Params().Name != "P-256" {
		t.Fatalf("the server key was not P-256")
	}
}
