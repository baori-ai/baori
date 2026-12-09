package location

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// unwritable is a folder no file can be written under.
const unwritable = "/dev/null/no"

// @obligation AC-34
// AC-34: a call is a repeat only of the release live now: deploy A, deploy B, deploy A again with a fresh sequence
// runs Driver.Deploy three times, while A again straight after is answered 200 with nothing deployed; one kept file
// per environment, not one per release or upload.
func TestAC34ARollForwardToAnEarlierReleaseDeploysIt(t *testing.T) {
	r := newDeployRig(t, nil)
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusCreated, "")
	r.send(t, stagingPath, r.upload(t, 2, 2)).is(t, http.StatusCreated, "")
	r.send(t, stagingPath, r.upload(t, 1, 3)).is(t, http.StatusCreated, "")
	r.send(t, stagingPath, r.upload(t, 1, 4)).is(t, http.StatusOK, "")
	if want := []string{image(1), image(2), image(1)}; !slices.Equal(r.deploy.deployed(), want) {
		t.Fatalf("Driver.Deploy ran %v, want %v", r.deploy.deployed(), want)
	}
	kept, err := os.ReadDir(filepath.Join(r.dir, "location-deployed"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("location-deployed holds %d files (%v), want the one live entry of staging", len(kept), err)
	}
}

// @obligation AC-26
// AC-26: a pinned rollback that fails too lists the rollback target in refused_releases as location-driver-failed
// beside the failed release, and the environment's live entry stays the earlier release.
func TestAC26AFailedRollbackIsListedInRefusedReleases(t *testing.T) {
	r := newDeployRig(t, nil)
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusCreated, "")
	r.deploy.fail[image(1)], r.deploy.fail[image(2)] = true, true
	r.send(t, stagingPath, r.upload(t, 2, 2)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.recorder.has(t, staging, release(2), chain.CodeLocationDriverFailed)
	r.recorder.has(t, staging, release(1), chain.CodeLocationDriverFailed)
	if was, ok := r.handler.memo.of(keyOf(place, staging)); !ok || was.Release != release(1) {
		t.Fatalf("the live entry is %+v, want release 1", was)
	}
}

// @obligation AC-26
// AC-26: a live release whose entry cannot be kept is answered state-not-writable and listed in refused_releases,
// never dropped silently.
func TestAC26ALiveReleaseThatCannotBeKeptIsRefused(t *testing.T) {
	r := newDeployRig(t, nil)
	r.handler.memo.dir = unwritable
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	r.recorder.has(t, staging, release(1), chain.CodeStateNotWritable)
}

// @obligation AC-26
// AC-26: an upload deployed to one location and replayed to another location the same environment is attached under
// is refused desired-old-sequence: the attachment is read by location and environment and the sequence is one per
// environment, so Driver.Deploy ran once.
func TestAC26AnUploadReplayedToAnotherLocationIsRefused(t *testing.T) {
	r := newDeployRig(t, nil)
	if err := r.attached.Mark("eu-other", staging, Attachment{Account: "210987654321", Region: roleRegion}); err != nil {
		t.Fatal(err)
	}
	body := r.upload(t, 1, 1)
	r.send(t, stagingPath, body).is(t, http.StatusCreated, "")
	r.send(t, locations+"eu-other/environments/"+staging+"/desired", body).is(t, http.StatusConflict,
		chain.CodeDesiredOldSequence)
	if len(r.deploy.images) != 1 || r.deploy.refs[0].ID != stagingRef {
		t.Fatalf("Driver.Deploy ran on %v, want once on the first location's environment", r.deploy.refs)
	}
}

// rotatedRoot is the conformance kit's trusted root with a serial past the shipped one.
func rotatedRoot(t *testing.T, serial int64) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../packages/contract/conformance/signing/roots/current.json")
	var file map[string]any
	if err == nil {
		err = json.Unmarshal(raw, &file)
	}
	if err != nil {
		t.Fatal(err)
	}
	file["serial"], file["expires_at"] = serial, "2099-11-25T00:00:00Z"
	out, _ := json.Marshal(file)
	return out
}

// @obligation AC-26
// AC-26: the deploy route checks the trusted root the main pipeline holds: a desired state naming a root the main
// pipeline rotated to is refused trusted-root-older before the rotation and deployed after it.
func TestAC26TheDeployRouteTakesARootTheMainPipelineRotatedTo(t *testing.T) {
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	main := &apply.Pipeline{Store: &egret.MemoryStore{}}
	r := newDeployRig(t, nil)
	r.handler.o.Pipeline.Roots = main.CurrentRoot
	r.ref = egret.RootRef{Serial: shipped.Serial() + 1}
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusConflict, string(dsse.CodeTrustedRootOlder))
	if err := main.InstallRoot(rotatedRoot(t, shipped.Serial()+1)); err != nil {
		t.Fatal(err)
	}
	r.send(t, stagingPath, r.upload(t, 1, 2)).is(t, http.StatusCreated, "")
	if len(r.deploy.images) != 1 {
		t.Fatalf("Driver.Deploy ran %d times, want once after the rotation", len(r.deploy.images))
	}
}

// @obligation AC-26
// AC-26: every deploy answer is typed JSON and not sniffable, so a name the caller sent never reaches a browser as a
// page: the 201, the repeat's 200 and the road's own refusal all carry application/json and nosniff.
func TestAC26EveryDeployAnswerIsTypedJSON(t *testing.T) {
	r := newDeployRig(t, nil)
	body := r.upload(t, 1, 1)
	for _, got := range []sent{
		r.send(t, stagingPath, body), r.send(t, stagingPath, body), r.put(t, stagingPath, "text/html", body),
	} {
		if got.header.Get("Content-Type") != "application/json" || got.header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("a deploy answered %d with headers %v, want application/json and nosniff", got.status, got.header)
		}
	}
}
