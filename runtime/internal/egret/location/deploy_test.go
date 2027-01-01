package location

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The names the deploy tests use more than once.
const (
	desiredMedia = "application/vnd.baori.desired-upload.v1+json"
	stagingPath  = attachPath + staging + "/desired"
	registry     = "registry.example/acme/agent"
	stagingRef   = "baori-env-staging"
)

// server is the id of the gate's server the desired states name.
var server = strings.Repeat("ab", 32) //nolint:gochecknoglobals // a fixed test id

// release gives a release digest, and image an image digest, made of one repeated hex digit.
func release(n int) string { return "sha256:" + strings.Repeat(string("0123456789abcdef"[n]), 64) }

func image(n int) string { return "sha256:" + strings.Repeat(string("fedcba9876543210"[n]), 64) }

// deployDriver records each Deploy and fails the images in fail.
type deployDriver struct {
	drivers.Driver
	mu     sync.Mutex
	refs   []drivers.EnvironmentRef
	images []drivers.ImageRef
	fail   map[string]bool
	// wrongKey is the digest of the image another key signed.
	wrongKey string
	// refuses is what every deploy is refused with.
	refuses error
}

func (d *deployDriver) Deploy(_ context.Context, ref drivers.EnvironmentRef, img drivers.ImageRef,
) (drivers.Release, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.refs, d.images = append(d.refs, ref), append(d.images, img)
	if d.refuses != nil {
		return drivers.Release{}, d.refuses
	}
	if img.Digest == d.wrongKey {
		return drivers.Release{}, imagesig.ErrWrongKey
	}
	if d.fail[img.Digest] {
		return drivers.Release{}, errors.New("UpdateFunctionCode failed for arn:aws:lambda:eu-west-1:123456789012")
	}
	return drivers.Release{Digest: img.Digest}, nil
}

func (d *deployDriver) deployed() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, img := range d.images {
		out = append(out, img.Digest)
	}
	return out
}

// recorder is the release recorder the pipeline and the route list refused releases in.
type recorder struct {
	mu   sync.Mutex
	rows []string
}

func (r *recorder) Refused(string, string) {}

func (r *recorder) RefusedRelease(environment, release, code string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows = append(r.rows, environment+" "+release+" "+code)
}

func (r *recorder) has(t *testing.T, environment, release, code string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Contains(r.rows, environment+" "+release+" "+code) {
		t.Fatalf("refused_releases %v does not list %s %s %s", r.rows, environment, release, code)
	}
}

// refusing is a policy check and a release gate that refuse one release each.
type refusing struct{ policy, gate string }

func (f refusing) Check(_ context.Context, desired egret.DesiredState) error {
	if desired.ReleaseDigest == f.policy {
		return chain.Refuse(chain.CodePolicyExpired)
	}
	return nil
}

func (f refusing) Admit(_ context.Context, desired egret.DesiredState, _, _ []byte) error {
	if desired.ReleaseDigest == f.gate {
		return chain.Refuse("release-outside-policy")
	}
	return nil
}

// @obligation AC-25
// AC-25: a signed desired upload for an attached environment passes the desired road and the pipeline and is deployed
// by one Driver.Deploy on the attached environment with the image the desired state pins; the answer names resources.
func TestAC25ASignedUploadForAnAttachedEnvironmentDeploysThroughDriverDeploy(t *testing.T) {
	r := newDeployRig(t, nil)
	got := r.send(t, stagingPath, r.upload(t, 1, 1))
	got.is(t, http.StatusCreated, "")
	var answer Answer
	if err := json.Unmarshal(got.raw, &answer); err != nil || answer.Location != place || answer.Environment != staging {
		t.Fatalf("the answer %s is not the location answer", got.raw)
	}
	if len(r.deploy.images) != 1 || r.deploy.refs[0].ID != stagingRef {
		t.Fatalf("Driver.Deploy ran %d times on %v, want once on the attached environment", len(r.deploy.images),
			r.deploy.refs)
	}
	img := r.deploy.images[0]
	if img.Digest != image(1) || img.Repository != registry || string(img.Payload) != "payload" ||
		string(img.Signature) != "signature" {
		t.Fatalf("Driver.Deploy got %+v, not the pinned image", img)
	}
}

// @obligation AC-26
// AC-26: an upload the policy check or the release gate refuses, one for an environment not attached and one with an
// action off the gate's list are refused with their code before any Deploy, and each is listed in refused_releases.
func TestAC26RefusedUploadsAnswerTheirCodeAndAreListedInRefusedReleases(t *testing.T) {
	r := newDeployRig(t, nil)
	r.send(t, stagingPath, r.upload(t, 7, 1)).is(t, http.StatusForbidden, chain.CodePolicyExpired)
	r.recorder.has(t, staging, release(7), chain.CodePolicyExpired)
	r.send(t, stagingPath, r.upload(t, 8, 2)).is(t, http.StatusConflict, "release-outside-policy")
	r.recorder.has(t, staging, release(8), "release-outside-policy")
	r.send(t, stagingPath, r.upload(t, 2, 3, egret.ActionStop)).is(t, http.StatusConflict, egret.CodeActionOffList)
	r.recorder.has(t, staging, release(2), egret.CodeActionOffList)
	r.attached.Dir = t.TempDir()
	r.send(t, stagingPath, r.upload(t, 3, 4)).is(t, http.StatusConflict, chain.CodeLocationNotAttached)
	r.recorder.has(t, staging, release(3), chain.CodeLocationNotAttached)
	if len(r.deploy.images) != 0 {
		t.Fatalf("Driver.Deploy ran for a refused upload: %v", r.deploy.deployed())
	}
}

// @obligation AC-26
// AC-26: a Driver.Deploy failure takes the pinned rollback: the environment's last live release is deployed again
// through Driver.Deploy, the call is answered location-driver-failed and listed in refused_releases.
func TestAC26ADeployFailureTakesThePinnedRollbackThroughDriverDeploy(t *testing.T) {
	r := newDeployRig(t, nil)
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusCreated, "")
	r.deploy.fail[image(2)] = true
	got := r.send(t, stagingPath, r.upload(t, 2, 2))
	got.is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	if want := []string{image(1), image(2), image(1)}; !slices.Equal(r.deploy.deployed(), want) {
		t.Fatalf("Driver.Deploy ran %v, want the release, the failed one, then the pinned rollback %v",
			r.deploy.deployed(), want)
	}
	r.recorder.has(t, staging, release(2), chain.CodeLocationDriverFailed)
	if strings.Contains(string(got.raw), "arn:") {
		t.Fatalf("the answer %s carries the driver's error", got.raw)
	}
	fresh := newDeployRig(t, nil)
	fresh.deploy.fail[image(3)] = true
	fresh.send(t, stagingPath, fresh.upload(t, 3, 1)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	if len(fresh.deploy.images) != 1 {
		t.Fatalf("with no live release before, nothing is rolled back to: %v", fresh.deploy.deployed())
	}
}

// @obligation AC-34
// AC-34: the same upload again, and a new upload of a release already deployed to the environment, answer 200 with the
// first outcome; Driver.Deploy ran once.
func TestAC34ARepeatedDeployReturnsTheFirstOutcomeAndDeploysOnce(t *testing.T) {
	r := newDeployRig(t, nil)
	body := r.upload(t, 1, 1)
	first := r.send(t, stagingPath, body)
	first.is(t, http.StatusCreated, "")
	again := r.send(t, stagingPath, body)
	again.is(t, http.StatusOK, "")
	r.send(t, stagingPath, r.upload(t, 1, 2)).is(t, http.StatusOK, "")
	if string(again.raw) != string(first.raw) {
		t.Fatalf("the repeat answered %s, want the first answer %s", again.raw, first.raw)
	}
	if len(r.deploy.images) != 1 {
		t.Fatalf("Driver.Deploy ran %d times, want once", len(r.deploy.images))
	}
}

// @obligation AC-26
// AC-26: the path is checked first: a bad location or environment name is refused before the body is read; the road's
// own refusals (wrong media type, a body over the limit) are answered as the road answers them.
func TestAC26ThePathAndTheRoadAreCheckedBeforeTheGate(t *testing.T) {
	r := newDeployRig(t, nil)
	body := r.upload(t, 1, 1)
	r.send(t, locations+"Bad_Place/environments/staging/desired", body).is(t, http.StatusConflict,
		chain.CodeLocationNotAttached)
	r.send(t, attachPath+"Bad_Env/desired", body).is(t, http.StatusConflict, chain.CodeLocationNotAttached)
	r.put(t, stagingPath, "text/plain", body).is(t, http.StatusBadRequest, chain.CodeWrongMediaType)
	r.send(t, stagingPath, make([]byte, chain.LocationDeployRoute().MaxBody+1)).is(t, http.StatusRequestEntityTooLarge,
		chain.CodeBodyTooLarge)
	if len(r.deploy.images) != 0 {
		t.Fatal("Driver.Deploy ran for a call refused on its path")
	}
}

// @obligation AC-26
// AC-26: the gate fails closed: an attachment that cannot be read, a runner called outside the route and an executor
// with no driver bound refuse, and a kept attachment reads back while one that cannot be written is an error.
func TestAC26TheDeployGateFailsClosedWithoutItsParts(t *testing.T) {
	r := newDeployRig(t, nil)
	if err := os.WriteFile(r.attached.path(place, staging), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	if got := (gateRunner{h: r.handler}).Run(context.Background(), seams.DesiredUpload{}); got.Code !=
		chain.CodeStateNotWritable {
		t.Fatalf("a runner called outside the route answered %+v", got)
	}
	reports := (&DriverExecutor{}).Apply(egret.DesiredState{Actions: []egret.Action{egret.ActionReplace}})
	if len(reports) != 1 || reports[0].Code != chain.CodeLocationDriverFailed {
		t.Fatalf("an executor with no driver reported %+v", reports)
	}
	if err := (&AttachedFiles{Dir: unwritable}).Mark(place, staging, Attachment{}); err == nil {
		t.Fatal("an attachment that cannot be written was kept")
	}
	if _, ok, err := (&AttachedFiles{Dir: t.TempDir()}).Of(place, qa); ok || err != nil {
		t.Fatalf("an environment never attached reads as attached (%v, %v)", ok, err)
	}
}

// A gate with no image key refuses every deploy before the road takes its sequence, and lists the refusal; the image
// signed with another key is refused with its own code, and nothing is rolled back for it.
//
// @obligation AC-50
func TestAC50TheImageKeyRefusalsHaveTheirOwnCodesAndRollNothingBack(t *testing.T) {
	r := newDeployRig(t, nil)
	r.noKey = true
	r.mount()
	body := r.upload(t, 1, 1)
	for range 2 {
		r.send(t, stagingPath, body).is(t, http.StatusConflict, chain.CodeGateImageKeyMissing)
	}
	r.recorder.has(t, staging, release(1), chain.CodeGateImageKeyMissing)
	r.noKey = false
	r.mount()
	r.send(t, stagingPath, body).is(t, http.StatusCreated, "")
	r.deploy.wrongKey = image(2)
	r.send(t, stagingPath, r.upload(t, 2, 2)).is(t, http.StatusConflict, chain.CodeGateImageKeyWrong)
	if want := []string{image(1), image(2)}; !slices.Equal(r.deploy.deployed(), want) {
		t.Fatalf("AC-50 Driver.Deploy ran %v, want %v", r.deploy.deployed(), want)
	}
}

// An upload for one location, sent first to another behind the same connector and then to its own, is refused at the
// other with nothing deployed and no sequence taken, and the same bytes succeed once at its own. One that names no
// location is refused at both, in both orders, also when an older connector kept it as the live upload.
//
// @obligation AC-72
func TestAC72AnUploadGoesLiveOnlyAtTheLocationItWasSignedFor(t *testing.T) {
	r := newDeployRig(t, nil)
	const other = "berlin"
	attachment := Attachment{LocationID: "123456789012:eu-west-1", EnvironmentID: "baori-env-berlin"}
	if err := r.attached.Mark(other, staging, attachment); err != nil {
		t.Fatal(err)
	}
	otherPath := locations + other + "/environments/staging/desired"
	body := r.upload(t, 1, 5)
	for range 2 {
		r.send(t, otherPath, body).is(t, http.StatusConflict, chain.CodeDesiredOtherLocation)
	}
	r.recorder.has(t, staging, release(1), chain.CodeDesiredOtherLocation)
	r.send(t, stagingPath, body).is(t, http.StatusCreated, "")
	r.send(t, stagingPath, body).is(t, http.StatusOK, "")
	r.send(t, otherPath, body).is(t, http.StatusConflict, chain.CodeDesiredOtherLocation)
	for i, paths := range [][]string{{otherPath, stagingPath}, {stagingPath, otherPath}} {
		none := r.uploadFor(t, "", 2, int64(6+i))
		for _, path := range paths {
			r.send(t, path, none).is(t, http.StatusConflict, chain.CodeDesiredOtherLocation)
		}
	}
	kept := r.uploadFor(t, "", 1, 9)
	if err := r.handler.memo.put(keyOf(place, staging), live{Release: release(1), Upload: digestOf(kept)}); err != nil {
		t.Fatal(err)
	}
	r.send(t, stagingPath, kept).is(t, http.StatusConflict, chain.CodeDesiredOtherLocation)
	if want := []string{image(1)}; !slices.Equal(r.deploy.deployed(), want) {
		t.Fatalf("AC-72 Driver.Deploy ran %v, want once %v", r.deploy.deployed(), want)
	}
}

// fullDriver is a driver whose Deploy is held back by the releases that hold waiting runs once so many deploys ran.
type fullDriver struct {
	*deployDriver
	after int
}

func (d fullDriver) Deploy(ctx context.Context, ref drivers.EnvironmentRef, img drivers.ImageRef,
) (drivers.Release, error) {
	if len(d.deployed()) >= d.after {
		return drivers.Release{}, &drivers.PinLimitError{Releases: 6, Allowed: 5}
	}
	return d.deployDriver.Deploy(ctx, ref, img)
}

func (d fullDriver) Restore(ctx context.Context, ref drivers.EnvironmentRef, img drivers.ImageRef,
) (drivers.Release, error) {
	return d.deployDriver.Deploy(ctx, ref, img)
}

// @obligation AC-103
// AC-103: the gate goes back to the last live release after a failed deploy however many older releases hold waiting
// runs.
func TestAC103TheGatesWayBackIsNotHeldBackByWaitingRuns(t *testing.T) {
	full := fullDriver{after: 2}
	r := newDeployRig(t, func(context.Context, Place) (drivers.Driver, error) { return full, nil })
	full.deployDriver = r.deploy
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusCreated, "")
	r.deploy.fail[image(2)] = true
	r.send(t, stagingPath, r.upload(t, 2, 2)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	if want := []string{image(1), image(2), image(1)}; !slices.Equal(r.deploy.deployed(), want) {
		t.Fatalf("AC-103 the driver deployed %v, want the way back to the first %v", r.deploy.deployed(), want)
	}
}
