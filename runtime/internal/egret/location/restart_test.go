package location

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// deployRig is the deploy route on a mux over the real desired road and apply pipeline, with staging attached.
type deployRig struct {
	rig
	w           world
	deploy      *deployDriver
	recorder    *recorder
	handler     *deployHandler
	attached    *AttachedFiles
	base        Options
	pipelineDir string
	ref         egret.RootRef
	noKey       bool
}

func newDeployRig(t *testing.T, driverFor func(context.Context, Place) (drivers.Driver, error)) deployRig {
	t.Helper()
	w := newWorld(t)
	r := deployRig{rig: newRig(t, w, nil), w: w, deploy: &deployDriver{fail: map[string]bool{}}, recorder: &recorder{}}
	r.attached, r.pipelineDir = &AttachedFiles{Dir: r.dir}, t.TempDir()
	if err := r.attached.Mark(place, staging, Attachment{
		Account: "123456789012", Region: "eu-central-1", LocationID: "123456789012:eu-central-1",
		EnvironmentID: stagingRef,
	}); err != nil {
		t.Fatal(err)
	}
	if driverFor == nil {
		driverFor = func(context.Context, Place) (drivers.Driver, error) { return r.deploy, nil }
	}
	r.base = Options{
		Signers: w.signers, Driver: r.driver, DriverFor: driverFor, Attached: r.attached, Nonces: &NonceFiles{Dir: r.dir},
		Audit: &AuditLog{W: r.audit}, Company: "acme-gate", Now: clockNow,
		Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}},
	}
	r.mount()
	return r
}

// mount builds the three routes again over the same folders, as a restarted connector does: a new deploy handler, a
// new pipeline and store, a new desired road with its own sequences, and only the files kept.
func (r *deployRig) mount() {
	o := DeployOptions{
		Options: r.base,
		Pipeline: &apply.Pipeline{
			Store: &egret.MemoryStore{}, Clock: clock{now: clockNow}, Record: r.recorder, Dir: r.pipelineDir,
			PolicyCheck: refusing{policy: release(7)}, ReleaseGate: refusing{gate: release(8)},
		},
		Road: func(runner seams.DesiredRunner, check seams.DesiredCheck) http.Handler {
			return road.NewDesiredHandler(road.DesiredOptions{
				Signers: r.base.Signers, Runner: runner, Check: check, Server: func() string { return server }, Now: clockNow,
				Limiter: r.base.Limiter,
			})
		},
		Releases: r.recorder, NoImageKey: r.noKey,
	}
	r.handler, _ = NewDeployHandler(o).(*deployHandler)
	r.mux = http.NewServeMux()
	r.mux.Handle(chain.LocationPattern, NewCreateHandler(r.base))
	r.mux.Handle(chain.LocationEnvironmentPattern, NewAttachHandler(r.base))
	r.mux.Handle(chain.LocationDeployPattern, r.handler)
}

// upload is a desired upload for staging in place, signed by the person's key, with these actions.
func (r deployRig) upload(t *testing.T, n int, sequence int64, actions ...egret.Action) []byte {
	t.Helper()
	return r.uploadFor(t, place, n, sequence, actions...)
}

// uploadFor is an upload that names a location, or none.
func (r deployRig) uploadFor(t *testing.T, location string, n int, sequence int64, actions ...egret.Action) []byte {
	t.Helper()
	if actions == nil {
		actions = []egret.Action{egret.ActionPull, egret.ActionVerifyImage, egret.ActionReplace, egret.ActionHealth}
	}
	desired := egret.DesiredState{
		Environment: staging, Server: server, Location: location, ReleaseDigest: release(n),
		Registry: registry, ImageDigest: image(n),
		ImagePayload: base64.StdEncoding.EncodeToString([]byte("payload")), ImageSignature: "signature",
		Actions: actions, ContractVersion: egret.ContractVersion, Freshness: egret.Freshness{Sequence: sequence},
		TrustedRootRef: r.ref,
	}
	payload, err := json.Marshal(desired)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := r.w.keys[person].signer.Sign(dsse.PayloadTypeC9DesiredState, payload)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{
		"desired": json.RawMessage(envelope), "release_bundle": base64.StdEncoding.EncodeToString([]byte("bundle")),
	})
	return body
}

func (r deployRig) send(t *testing.T, path string, body []byte) sent {
	t.Helper()
	return r.put(t, path, desiredMedia, body)
}

// @obligation AC-26
// AC-26: the pinned rollback survives a restart: after a live deploy, a new deploy handler over the same folder takes
// a failed Deploy back to that release through Driver.Deploy, and the kept files are 0600.
func TestAC26ThePinnedRollbackTargetSurvivesARestart(t *testing.T) {
	r := newDeployRig(t, nil)
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusCreated, "")
	r.mount()
	r.deploy.fail[image(2)] = true
	r.send(t, stagingPath, r.upload(t, 2, 2)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	if want := []string{image(1), image(2), image(1)}; !slices.Equal(r.deploy.deployed(), want) {
		t.Fatalf("after a restart Driver.Deploy ran %v, want the pinned rollback %v", r.deploy.deployed(), want)
	}
	kept, err := os.ReadDir(filepath.Join(r.dir, "location-deployed"))
	if err != nil || len(kept) == 0 {
		t.Fatalf("nothing kept in location-deployed (%v)", err)
	}
	for _, entry := range kept {
		info, err := entry.Info()
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("kept file %s is not 0600 (%v)", entry.Name(), err)
		}
	}
}

// @obligation AC-34
// AC-34: the repeat answers survive a restart: a new deploy handler over the same folder answers the same bytes, and
// a new upload of the release already deployed, 200 with the first outcome; Driver.Deploy ran once.
func TestAC34ARepeatedDeployAfterARestartReturnsTheFirstOutcome(t *testing.T) {
	r := newDeployRig(t, nil)
	body := r.upload(t, 1, 1)
	first := r.send(t, stagingPath, body)
	first.is(t, http.StatusCreated, "")
	r.mount()
	again := r.send(t, stagingPath, body)
	again.is(t, http.StatusOK, "")
	r.mount()
	r.send(t, stagingPath, r.upload(t, 1, 2)).is(t, http.StatusOK, "")
	if string(again.raw) != string(first.raw) || len(r.deploy.images) != 1 {
		t.Fatalf("after a restart the repeat answered %s and Driver.Deploy ran %d times, want %s once", again.raw,
			len(r.deploy.images), first.raw)
	}
	m := memo{dir: filepath.Join(r.dir, "missing"), kept: map[string]live{}}
	if _, ok := m.of(keyOf(place, staging)); ok {
		t.Fatal("a memo with no file read a value")
	}
	m.dir = unwritable
	if err := m.put("k", live{Release: release(1)}); err == nil {
		t.Fatal("a memo whose file cannot be written answered no error")
	}
	if got, ok := m.of("k"); !ok || got.Release != release(1) {
		t.Fatalf("a memo whose file cannot be written lost the value in memory (%+v, %v)", got, ok)
	}
}
