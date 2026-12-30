package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
)

const (
	gateRepository = "123456789012.dkr.ecr.eu-west-1.amazonaws.com/acme/agent"
	deployPath     = locationPath + "/environments/" + stagingEnv + "/desired"
)

// fakeAWS answers the calls a deploy, a wake and an emergency stop make, and keeps each one.
type fakeAWS struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeAWS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path+" "+string(raw))
	f.mu.Unlock()
	if strings.Contains(string(raw), "AssumeRole") {
		(&stsAnswer{}).ServeHTTP(w, r)
		return
	}
	_, _ = fmt.Fprint(w, `{"Versions":[],"items":[],"Version":"1","FunctionUrl":"https://door.example",`+
		`"State":"Active","LastUpdateStatus":"Successful",`+
		`"Configuration":{"State":"Active","LastUpdateStatus":"Successful"}}`)
}

// seen gives the calls so far that hold the text.
func (f *fakeAWS) seen(text string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var held []string
	for _, one := range f.calls {
		if strings.Contains(one, text) {
			held = append(held, one)
		}
	}
	return held
}

// keyRig is a connector whose location gate runs the real AWS driver on the fake AWS, with staging attached.
type keyRig struct {
	*unblockRig
	cloud  *fakeAWS
	base   map[string]string
	signer *drivertest.Signer
}

func newKeyRig(t *testing.T) *keyRig {
	t.Helper()
	r := &keyRig{unblockRig: newUnblockRig(t, nil), cloud: &fakeAWS{}, signer: drivertest.NewSigner(t)}
	server := httptest.NewServer(r.cloud)
	t.Cleanup(server.Close)
	r.base = map[string]string{
		locationDriverSetting: awsdriver.Target, aws.EndpointKey: server.URL, call.KeyAccess: "AKIABASEKEY",
		call.KeySecret: "base-secret", assume.KeyRoleARN: askedRoleARN, assume.KeyExternalID: askedExternalID,
	}
	attached := &location.AttachedFiles{Dir: r.dir}
	if err := attached.Mark(placeName, stagingEnv, location.Attachment{
		Account: "123456789012", Region: placeRegion, LocationID: testPlaceID, EnvironmentID: r.environment().ID,
	}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *keyRig) environment() drivers.EnvironmentRef {
	place := drivers.LocationRef{ID: testPlaceID}
	return drivers.EnvironmentRef{Location: place, ID: awsdriver.EnvironmentID(place, drivers.Environment{
		Name: stagingEnv, Company: placeCompany,
	})}
}

// started wires the connector again with the image key, or with none.
func (r *keyRig) started(t *testing.T, key string) (wiring, public, error) {
	t.Helper()
	r.base[imageKeySetting] = key
	return gateParts(t, r.unblockRig, r.base)
}

// upload is a signed deploy of an image the rig's signer signed.
func (r *keyRig) upload(t *testing.T, sequence int64) []byte {
	t.Helper()
	image := r.signer.Image(t, gateRepository, drivertest.Digest(1))
	doc := desiredDoc(r.first, r.server, sequence, releaseOne)
	doc["location"] = placeName
	doc["registry"], doc["image_digest"] = image.Repository, image.Digest
	doc["image_payload"] = base64.StdEncoding.EncodeToString(image.Payload)
	doc["image_signature"] = string(image.Signature)
	return desiredUpload(t, r.one, doc)
}

// deploy sends an upload to the deploy route of a gate with the key. The release gate reads the image from a local
// engine, which no test has, so it admits the release here; the signer, the policy and the image are really checked.
func (r *keyRig) deploy(t *testing.T, key string, body []byte) reply {
	t.Helper()
	w, on, err := r.started(t, key)
	if err != nil {
		t.Fatal(err)
	}
	signers := policyapi.Signers(on.chain.policies)
	options := w.deployOptions(on, signers, w.locationOptions(on, signers))
	options.Pipeline.ReleaseGate = nil
	mux := http.NewServeMux()
	mux.Handle(chain.LocationDeployPattern, location.NewDeployHandler(options))
	server := httptest.NewServer(mux)
	defer server.Close()
	return sendTo(t, server.URL, http.MethodPut, deployPath, map[string]string{typeHeader: desiredType}, body)
}

// @obligation AC-49
func TestAC49ASignedDeployIsAcceptedByTheRealAWSDriverUnderTheImageKey(t *testing.T) {
	r := newKeyRig(t)
	got := r.deploy(t, string(r.signer.PublicPEM(t)), r.upload(t, 1))
	if got.status != http.StatusCreated {
		t.Fatalf("AC-49 the deploy answered %d %s after %v", got.status, got.body, r.cloud.seen(""))
	}
	image := gateRepository + "@" + drivertest.Digest(1)
	if len(r.cloud.seen("AssumeRole")) != 1 || len(r.cloud.seen(image)) != 1 {
		t.Fatalf("AC-49 AWS saw %v, want one role and one update to %s", r.cloud.seen(""), image)
	}
}

// @obligation AC-50
func TestAC50AnImageSignedWithAnotherKeyIsRefusedWithItsOwnCode(t *testing.T) {
	r := newKeyRig(t)
	got := r.deploy(t, string(drivertest.NewSigner(t).PublicPEM(t)), r.upload(t, 1))
	if got.status != http.StatusConflict || got.code != chain.CodeGateImageKeyWrong ||
		!strings.Contains(got.body, imageKeySetting) {
		t.Fatalf("AC-50 the deploy answered %d %s", got.status, got.body)
	}
	if calls := r.cloud.seen("functions"); len(calls) != 0 {
		t.Fatalf("AC-50 a refused image reached AWS: %v", calls)
	}
}

// With no key the connector starts and says so once, a deploy is refused before AWS is called and before its sequence
// is taken, so the same upload passes once the key is set, and a stop and a wake still work.
//
// @obligation AC-50
func TestAC50AGateWithNoImageKeyRefusesEveryDeployAndStillStopsAndWakes(t *testing.T) {
	r := newKeyRig(t)
	w, on, err := r.started(t, "")
	if err != nil {
		t.Fatalf("AC-50 no key stopped the start: %v", err)
	}
	if log, ok := w.log.(*bytes.Buffer); !ok || strings.Count(log.String(), imageKeySetting+" is not set") != 1 {
		t.Fatalf("AC-50 the start logged %v", w.log)
	}
	server := httptest.NewServer(w.publicMux(on))
	defer server.Close()
	body := r.upload(t, 1)
	for range 2 {
		got := sendTo(t, server.URL, http.MethodPut, deployPath, map[string]string{typeHeader: desiredType}, body)
		if got.status != http.StatusConflict || got.code != chain.CodeGateImageKeyMissing {
			t.Fatalf("AC-50 the deploy answered %d %s", got.status, got.body)
		}
	}
	if calls := r.cloud.seen(""); len(calls) != 0 {
		t.Fatalf("AC-50 a gate with no key called AWS: %v", calls)
	}
	r.stopsAndWakes(t, on)
	if got := r.deploy(t, string(r.signer.PublicPEM(t)), body); got.status != http.StatusCreated {
		t.Fatalf("AC-50 the same upload answered %d %s once the key was set", got.status, got.body)
	}
}

func (r *keyRig) stopsAndWakes(t *testing.T, on public) {
	t.Helper()
	place := location.Place{Location: placeName, Account: "123456789012", Region: placeRegion}
	driver, err := on.road.roleOf(t.Context(), place)
	if err != nil {
		t.Fatal(err)
	}
	if err := driver.EmergencyStop(t.Context(), r.environment()); err != nil {
		t.Errorf("AC-50 a gate with no key could not stop: %v", err)
	}
	if err := driver.Wake(t.Context(), r.environment()); err != nil {
		t.Errorf("AC-50 a gate with no key could not wake: %v", err)
	}
}

// @obligation AC-50
func TestAC50AnImageKeyThatCannotBeReadStopsTheStart(t *testing.T) {
	r := newKeyRig(t)
	if _, _, err := r.started(t, "not a key"); err == nil || !strings.Contains(err.Error(), imageKeySetting) {
		t.Fatalf("AC-50 the start gave %v, want it stopped naming %s", err, imageKeySetting)
	}
}
