package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

func uploadOf(digest string, approval []byte) seams.DesiredUpload {
	return seams.DesiredUpload{
		Environment: "production", Desired: egret.DesiredState{ReleaseDigest: digest}, ApprovalBundle: approval,
	}
}

// @obligation UE-25
// TestUE25AWaitingProductionUploadRunsOnceItIsConfirmed proves the Go live runner keeps a production upload that waits
// for its confirmation, runs it once when a person confirms it, reads when its Touch ID approval was issued, and keeps
// at most eight waiting.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestUE25AWaitingProductionUploadRunsOnceItIsConfirmed(t *testing.T) {
	inner := &seams.FakeDesiredRunner{Outcome: seams.Outcome{Stage: seams.StageReceived, Pending: true}}
	runner := &goLiveRunner{
		inner: inner, waiting: &waitingUploads{held: map[string]seams.DesiredUpload{}},
		progress: &road.Progress{},
	}
	key := newSigningKey(t)
	statement, _ := json.Marshal(contract.ApprovalStatement{IssuedAt: "2026-11-25T10:00:00Z"})
	approval := bundleOf(dsse.PayloadTypeApprovalStatement, statement, key)
	if outcome := runner.Run(t.Context(), uploadOf(releaseOne, approval)); !outcome.Pending {
		t.Fatalf("the upload did not wait: %+v", outcome)
	}
	issued, ok := runner.coSigned(t.Context(), releaseOne)
	if !ok || issued.Format("2006-01-02T15:04:05Z") != "2026-11-25T10:00:00Z" {
		t.Fatalf("the approval was issued at %v %v", issued, ok)
	}
	runner.confirmed(t.Context(), seams.Confirmation{ReleaseDigest: releaseOne})
	if len(inner.Runs()) != 2 {
		t.Fatalf("the confirmation ran %d uploads", len(inner.Runs()))
	}
	inner.Outcome = seams.Outcome{Stage: seams.StageLive}
	runner.confirmed(t.Context(), seams.Confirmation{ReleaseDigest: releaseOne})
	runner.confirmed(t.Context(), seams.Confirmation{ReleaseDigest: releaseOne})
	if len(inner.Runs()) != 3 {
		t.Fatalf("a confirmation ran %d uploads, want the live one once", len(inner.Runs()))
	}
	if _, ok := runner.coSigned(t.Context(), releaseOne); ok {
		t.Fatal("a release no longer waiting has an approval time")
	}
	for name, bundle := range map[string][]byte{
		"no approval": nil, "not a bundle": []byte("x"),
		"not a statement": bundleOf(dsse.PayloadTypeApprovalStatement, []byte("[]"), key),
	} {
		runner.waiting.hold(uploadOf(releaseOne, bundle))
		if _, ok := runner.coSigned(t.Context(), releaseOne); ok {
			t.Errorf("%s gave an approval time", name)
		}
	}
	for i := range maxWaiting + 2 {
		runner.waiting.hold(uploadOf("sha256:"+strings.Repeat(string(rune('a'+i)), 64), nil))
	}
	if len(runner.waiting.held) != maxWaiting {
		t.Fatalf("kept %d waiting uploads", len(runner.waiting.held))
	}
}

type brokenState struct{ egret.MemoryStore }

func (*brokenState) Load() (egret.State, error) { return egret.State{}, errors.New("disk") }

// @obligation UE-24 UE-29
// TestUE29TheRoadPartsReadThePolicyTheStateAndTheOrigin proves the passkey persons are the distinct people of the
// policy in force, the viewing link keys come from the pinned set with its rotations, and the server name falls back
// to the origin's host.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE29TheRoadPartsReadThePolicyTheStateAndTheOrigin(t *testing.T) {
	on := servedParts(t)
	if persons, err := personsOf(on.chain)(t.Context()); err != nil || persons != nil {
		t.Fatalf("no policy gave persons %v %v", persons, err)
	}
	if err := firstPolicyOf(on.settings.Env, on.chain, on.road.feed)(t.Context()); err != nil {
		t.Fatal(err)
	}
	if persons, err := personsOf(on.chain)(t.Context()); err != nil || len(persons) != 1 || persons[0] != personOne {
		t.Fatalf("the policy gave persons %v %v", persons, err)
	}
	if _, err := statementKeys(&egret.MemoryStore{}, egret.Pinned{})(t.Context()); err != nil {
		t.Fatalf("the statement keys gave %v", err)
	}
	if _, err := statementKeys(&brokenState{}, egret.Pinned{})(t.Context()); err == nil {
		t.Fatal("an unreadable state gave statement keys")
	}
	for want, values := range map[string]map[string]string{
		"named.example":       {serverSetting: "named.example", originSetting: serverOrigin},
		"server.example.test": {originSetting: serverOrigin},
		"":                    {originSetting: "http://[::1"},
	} {
		if got := serverName(envFrom(values)); got != want {
			t.Errorf("server name %q, want %q", got, want)
		}
	}
}

// @obligation UE-24
// TestUE24TheRoadStoresRefuseAnOriginThatIsNotHTTPSAndAFolderThatIsNotWritable proves the connector stops at start on
// a passkey origin that is not https and on a folder its road stores cannot be made in.
func TestUE24TheRoadStoresRefuseAnOriginThatIsNotHTTPSAndAFolderThatIsNotWritable(t *testing.T) {
	on := servedParts(t)
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	dir := t.TempDir()
	if _, err := w.roadOf(envFrom(map[string]string{originSetting: "http://plain.example"}), dir, on.chain); err == nil ||
		!strings.Contains(err.Error(), originSetting) {
		t.Fatalf("a plain http origin gave %v", err)
	}
	for _, name := range []string{"fixit", "golive", "widening", viewLinksFile} {
		blocked := t.TempDir()
		if err := os.WriteFile(filepath.Join(blocked, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if name == viewLinksFile {
			_ = os.WriteFile(filepath.Join(blocked, name), []byte("{not json"), 0o600)
		}
		if _, err := w.roadOf(envFrom(nil), blocked, on.chain); err == nil {
			t.Errorf("a folder with %s blocked opened the road", name)
		}
	}
}
