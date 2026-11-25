//go:build dockerproofs

package main

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation AC-5
// @obligation AC-41
// TestComposeConnectorEnrolsSyncsAndDrivesARun brings the compose connector profile up from docker/runtime, the
// connector Dockerfile and the stand-in Egret Dockerfile with healthchecks and depends_on service_healthy, enrols with
// a code, confirms both fingerprints, waits for a sync signed as a DSSE envelope, applies a cosign-verified DSSE
// desired state, and posts to /api/runs from outside the containers: the run finishes and the next observed state
// counts it. Every wait is a bounded poll.
func TestComposeConnectorEnrolsSyncsAndDrivesARun(t *testing.T) {
	p := ready(t)
	before := p.applied(t)
	var started struct {
		RunID string `json:"runId"`
	}
	err := p.call(http.MethodPost, runtimeURL+"/api/runs", map[string]string{"agent": "refund"}, &started)
	if err != nil || started.RunID == "" {
		t.Fatalf("the guard did not start a run through POST /api/runs: %v", err)
	}
	var run struct {
		Run struct {
			Status string `json:"status"`
		} `json:"run"`
	}
	p.observed(t, func(o egret.ObservedState) bool {
		_ = p.call(http.MethodGet, runtimeURL+"/api/runs/"+started.RunID, nil, &run)
		return run.Run.Status == "completed" && o.Runs > before.Runs
	})
	if before.LastSeen == 0 || before.Health == "" {
		t.Fatalf("the observed state did not carry last seen and health: %+v", before)
	}
}

// @obligation AC-6
// @obligation AC-41
// TestComposeRefusesWrongSignature has the stand-in send a desired-state envelope signed by a key that is not pinned:
// it is refused with its dsse code, counted under Signature, and the applied config does not move.
func TestComposeRefusesWrongSignature(t *testing.T) {
	p := ready(t)
	before := p.applied(t)
	p.mode(t, "wrong-signature")
	after := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Signature > before.Refusals.Signature })
	refused := after.LastRefusal != nil && egret.IsSignatureCode(after.LastRefusal.Code)
	if !refused || after.ConfigVersion != before.ConfigVersion {
		t.Fatalf("a wrongly signed document was not refused or moved the state: %+v", after)
	}
}

// @obligation AC-7
// @obligation AC-41
// TestComposeRefusesOlderDocument has the stand-in send a signed document whose sequence is not above the last applied,
// then one reusing an accepted nonce: the first is refused with document-older under Document, the second with
// document-replay under Replay, and the applied config does not move.
func TestComposeRefusesOlderDocument(t *testing.T) {
	p := ready(t)
	before := p.applied(t)
	p.mode(t, "older")
	older := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Document > before.Refusals.Document })
	if older.LastRefusal.Code != egret.ErrOlder.Code || older.ConfigVersion != before.ConfigVersion {
		t.Fatalf("an older document was not refused as older: %+v", older)
	}
	p.mode(t, "replay")
	same := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Replay > older.Refusals.Replay })
	if same.LastRefusal.Code != egret.ErrReplay.Code || same.ConfigVersion != before.ConfigVersion {
		t.Fatalf("a document reusing an accepted nonce was not refused as a replay: %+v", same)
	}
}

// @obligation AC-8
// @obligation AC-41
// TestComposeRefusesActionOffList has the stand-in send a signed, newer document whose list holds write-config, then an
// action off the closed list: it is refused with action-off-list and the write-config before it never runs.
func TestComposeRefusesActionOffList(t *testing.T) {
	p := ready(t)
	before := p.applied(t)
	p.mode(t, "off-list")
	after := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Action > before.Refusals.Action })
	if after.LastRefusal.Code != egret.CodeActionOffList || after.ConfigVersion != before.ConfigVersion {
		t.Fatalf("an off-list document was refused only after partly running: %+v", after)
	}
}

// @obligation AC-9
// @obligation AC-41
// TestComposeReplayChangesNothing replays a captured earlier sync reply, whose nonce the connector still holds, and a
// document signed by a rotated-out key through the running sync loop: no state changes, each refusal is counted, and a
// replayed sync-call envelope is refused by the stand-in's nonce ledger.
func TestComposeReplayChangesNothing(t *testing.T) {
	p := ready(t)
	p.applied(t)
	before := p.applied(t)
	p.mode(t, "captured")
	captured := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Replay > before.Refusals.Replay })
	p.mode(t, "rotated-out")
	rotated := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Signature > before.Refusals.Signature })
	if captured.ConfigVersion != before.ConfigVersion || rotated.ConfigVersion != before.ConfigVersion {
		t.Fatalf("a replayed reply or a rotated-out document changed the state: %+v %+v", captured, rotated)
	}
	var replay map[string]bool
	err := p.call(http.MethodPost, standInURL+"/stand-in/replay-request", nil, &replay)
	if err != nil || !replay["refused"] {
		t.Fatalf("a replayed sync request was not refused: %v %v", replay, err)
	}
}

// @obligation AC-41
// @obligation AC-48
// TestComposeRefusesJWS has the stand-in send its desired state as a compact JWS, as an Egret not yet updated would:
// the connector refuses it with jws-refused, counts it under Signature, keeps syncing and the applied config does not
// move.
func TestComposeRefusesJWS(t *testing.T) {
	p := ready(t)
	before := p.applied(t)
	p.mode(t, "jws")
	after := p.observed(t, func(o egret.ObservedState) bool { return o.Refusals.Signature > before.Refusals.Signature })
	refused := after.LastRefusal != nil && after.LastRefusal.Code == string(dsse.CodeJWSRefused)
	if !refused || after.ConfigVersion != before.ConfigVersion || after.LastSeen < before.LastSeen {
		t.Fatalf("a JWS desired state was not refused with jws-refused or stalled the sync: %+v", after)
	}
}
