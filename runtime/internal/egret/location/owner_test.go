package location

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	serverdriver "github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

var gatePlace = drivers.Location{Account: "123456789012", Region: roleRegion} //nolint:gochecknoglobals // one place

const (
	otherPlace  = "eu-other"
	testCompany = "acme"
)

// attachRig is the attach route over a real driver and the attachment files, for the environment staging.
type attachRig struct {
	rig
	w        world
	cloud    *serverdriver.Driver
	attached *AttachedFiles
	calls    int
}

func newAttachRig(t *testing.T) *attachRig {
	t.Helper()
	w := newWorld(t)
	r := &attachRig{w: w, cloud: serverdriver.New(serverdriver.Config{Volumes: []string{"data"}}), rig: newRig(t, w, nil)}
	r.attached = &AttachedFiles{Dir: r.dir}
	mux := http.NewServeMux()
	mux.Handle(chain.LocationEnvironmentPattern, NewAttachHandler(Options{
		Signers: w.signers, Driver: r.cloud, Attached: r.attached, Nonces: &NonceFiles{Dir: r.dir},
		Audit: &AuditLog{W: r.audit}, Company: testCompany, Now: clockNow,
		Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}},
	}))
	r.mux = mux
	return r
}

// attach sends an attach of staging to a location.
func (r *attachRig) attach(t *testing.T, location string) sent {
	t.Helper()
	doc := only(request(nonce(r.calls)), staging)
	doc["location"] = location
	r.calls++
	return r.send(t, locations+location+"/environments/"+staging, r.w.bundle(t, person, doc))
}

// before attaches staging as a gate did before an environment knew its location, and keeps a record for each location
// with no location's name in it.
func (r *attachRig) before(t *testing.T, held ...string) drivers.EnvironmentRef {
	t.Helper()
	place, err := r.cloud.CreateLocation(t.Context(), gatePlace)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := r.cloud.AttachEnvironment(t.Context(), place, drivers.Environment{Name: staging, Company: testCompany})
	if err != nil {
		t.Fatal(err)
	}
	for _, location := range held {
		raw, _ := json.Marshal(map[string]string{
			"account": gatePlace.Account, "region": gatePlace.Region, "location_id": place.ID, "environment_id": ref.ID,
		})
		if err := writeKept(r.attached.path(location, staging), raw); err != nil {
			t.Fatal(err)
		}
	}
	return ref
}

func (r *attachRig) made(t *testing.T, ref drivers.EnvironmentRef) int {
	t.Helper()
	items, err := r.cloud.Inventory(t.Context(), ref.Location)
	if err != nil {
		t.Fatal(err)
	}
	return len(items)
}

func (r *attachRig) held(t *testing.T, location string) Attachment {
	t.Helper()
	held, found, err := r.attached.Of(location, staging)
	if err != nil || !found {
		t.Fatalf("%s has no attachment (%v)", location, err)
	}
	return held
}

// @obligation AC-46
func TestAC46AnEnvironmentAttachedBeforeKeepsItsIDAndNothingIsMadeTwice(t *testing.T) {
	r := newAttachRig(t)
	ref := r.before(t, place)
	before := r.made(t, ref)
	for range 2 {
		r.attach(t, place).is(t, http.StatusCreated, "")
		if held := r.held(t, place); held.EnvironmentID != ref.ID || held.Location != place || r.made(t, ref) != before {
			t.Fatalf("AC-46 attached again as %+v with %d resources, want %s with %d", held, r.made(t, ref), ref.ID, before)
		}
	}
	r.attach(t, otherPlace).is(t, http.StatusCreated, "")
	if held := r.held(t, otherPlace); held.EnvironmentID == ref.ID || r.made(t, ref) != 2*before {
		t.Fatalf("AC-46 another location got %+v with %d resources in all", held, r.made(t, ref))
	}
}

// @obligation AC-44
func TestAC44AnAttachOntoAnotherOwnersEnvironmentIsRefusedWithItsCode(t *testing.T) {
	r := newAttachRig(t)
	ref := r.before(t)
	place, _ := r.cloud.CreateLocation(t.Context(), gatePlace)
	named := drivers.Environment{Name: staging, Company: testCompany, Application: "desk"}
	taken, err := r.cloud.AttachEnvironment(t.Context(), place, named)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.attached.Mark(otherPlace, staging, Attachment{
		Account: gatePlace.Account, Region: gatePlace.Region, LocationID: place.ID, EnvironmentID: taken.ID,
	}); err != nil {
		t.Fatal(err)
	}
	before := r.made(t, ref)
	r.attach(t, otherPlace).is(t, http.StatusConflict, chain.CodeLocationShared)
	if r.made(t, ref) != before {
		t.Fatalf("AC-44 a refused attach made %d resources", r.made(t, ref)-before)
	}
	for err, want := range map[error]string{
		drivers.ErrUnclaimed: chain.CodeLocationUnclaimed, drivers.ErrOtherOwner: chain.CodeLocationShared,
		context.Canceled: chain.CodeLocationDriverFailed, nil: "",
	} {
		if got := attachCode(err); got != want {
			t.Errorf("AC-44 %v is answered %q, want %q", err, got, want)
		}
	}
	unwritten := filepath.Join(r.dir, attachedFolder, filepath.Base(r.attached.path(otherPlace, staging)))
	if err := os.WriteFile(unwritten, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.attach(t, otherPlace).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
}

// Two attachment records with one environment id: a deploy to either location is refused with a sentence that names
// both, and nothing is deployed.
//
// @obligation AC-46
func TestAC46ADeployToAnEnvironmentTwoLocationsHoldIsRefusedNamingBoth(t *testing.T) {
	r := newDeployRig(t, nil)
	held, _, err := r.attached.Of(place, staging)
	if err != nil {
		t.Fatal(err)
	}
	unnamed, _ := json.Marshal(Attachment{
		Account: held.Account, Region: held.Region, LocationID: held.LocationID, EnvironmentID: held.EnvironmentID,
	})
	if err := writeKept(r.attached.path(otherPlace, staging), unnamed); err != nil {
		t.Fatal(err)
	}
	for sequence, other := range []string{"another location", otherPlace} {
		got := r.send(t, stagingPath, r.upload(t, 1, int64(sequence+1)))
		got.is(t, http.StatusConflict, chain.CodeLocationShared)
		if !strings.Contains(string(got.raw), "The locations "+place+" and "+other+" hold one environment") {
			t.Fatalf("AC-46 the refusal says %s", got.raw)
		}
		checkAnswer(t, got)
		if err := r.attached.Mark(otherPlace, staging, held); err != nil {
			t.Fatal(err)
		}
	}
	r.recorder.has(t, staging, release(1), chain.CodeLocationShared)
	if ran := r.deploy.deployed(); len(ran) != 0 {
		t.Fatalf("AC-46 Driver.Deploy ran %v", ran)
	}
}

// @obligation AC-47
func TestAC47ADeployAnswersTheSecretsPathTheDriverKeeps(t *testing.T) {
	r := newDeployRig(t, nil)
	r.base.Names = func(_ drivers.LocationRef, environment drivers.EnvironmentRef) []Resource {
		return []Resource{{KindQueue, environment.ID + "-queue"}, {KindSecretsPath, "baori/" + environment.ID}}
	}
	r.mount()
	body := r.upload(t, 1, 1)
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		got := r.send(t, stagingPath, body)
		got.is(t, status, "")
		if !strings.Contains(string(got.raw), `[{"kind":"location","name":"`+place+`"},`+
			`{"kind":"secrets-path","name":"baori/`+stagingRef+`"}]`) {
			t.Fatalf("AC-47 the deploy answered %s", got.raw)
		}
	}
	if got := r.base.secretsPathOf(otherPlace, staging); got != nil {
		t.Fatalf("AC-47 a location with no attachment answered %v", got)
	}
}

// @obligation AC-44
func TestAC44TheLocationsOwnEnvironmentCarriesItsNameAsOwner(t *testing.T) {
	r := newAttachRig(t)
	r.attach(t, place).is(t, http.StatusCreated, "")
	items, err := r.cloud.Inventory(t.Context(), r.held(t, place).Ref().Location)
	if err != nil || len(items) == 0 {
		t.Fatalf("AC-44 the location holds %v (%v)", items, err)
	}
	for _, item := range items {
		if item.Tags[drivercommon.TagOwner] != place {
			t.Errorf("AC-44 %s names the owner %q, want %s", item.ID, item.Tags[drivercommon.TagOwner], place)
		}
	}
}
