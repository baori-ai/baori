package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
)

// The facts of the success-path tests: the company the environments belong to, the id of their location, the
// header that names a body, and the WebAuthn bits the wired passkey writes.
const (
	placeCompany   = "acme"
	placeRegion    = "eu-west-1"
	testPlaceID    = "123456789012:" + placeRegion
	typeHeader     = "Content-Type"
	wiredMapMajor  = 5
	wiredByteMajor = 2
	wiredTextMajor = 3
	wiredUPUV      = 0x01 | 0x04
	wiredAT        = 0x40
)

// placeDriver is a location driver that creates and attaches in memory, the way the AWS driver names its refs, and
// does nothing else.
type placeDriver struct {
	drivers.Driver
	mu       sync.Mutex
	attached []drivers.Environment
}

func (d *placeDriver) CreateLocation(_ context.Context, place drivers.Location) (drivers.LocationRef, error) {
	return drivers.LocationRef{ID: place.Account + ":" + place.Region}, nil
}

func (d *placeDriver) AttachEnvironment(_ context.Context, place drivers.LocationRef, environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.attached = append(d.attached, environment)
	return drivers.EnvironmentRef{Location: place, ID: awsdriver.EnvironmentID(place, environment)}, nil
}

// locationRequestWith is the location request with its own nonce, so two calls are two requests.
func locationRequestWith(t *testing.T, nonce string) []byte {
	t.Helper()
	return locationRequestAt(t, placeName, nonce)
}

// locationRequestAt is the location request of a location, with its own nonce.
func locationRequestAt(t *testing.T, place, nonce string) []byte {
	t.Helper()
	var request map[string]any
	if err := json.Unmarshal(locationRequest(), &request); err != nil {
		t.Fatal(err)
	}
	request[docNonce], request["location"] = nonce, place
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// drivenMux is the public mux the real wiring builds over the rig's folder and settings, with the location driver
// bound to driver, served on a test server.
func drivenMux(t *testing.T, r *unblockRig, driver drivers.Driver) *httptest.Server {
	t.Helper()
	w, on, err := gateParts(t, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	on.road.driver = driver
	server := httptest.NewServer(w.publicMux(on))
	t.Cleanup(server.Close)
	return server
}

// gateParts wires the connector again over the rig's folder and settings, with more settings over them, as a restart
// does; the error is the road's, which stops the start.
func gateParts(t *testing.T, r *unblockRig, more map[string]string) (wiring, public, error) {
	t.Helper()
	values := maps.Clone(r.env)
	values[locationCompanySetting] = placeCompany
	maps.Copy(values, more)
	env := envFrom(values)
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	parts, err := w.chainOf(env, r.dir)
	if err != nil {
		t.Fatal(err)
	}
	roads, err := w.roadOf(env, r.dir, parts)
	if err != nil {
		return w, public{}, err
	}
	s := egret.Settings{Env: env, Store: r.store, Environment: stagingEnv}
	pipe, _, err := w.pipeline(s, egret.Pinned{}, parts, roads)
	if err != nil {
		t.Fatal(err)
	}
	return w, public{chain: parts, road: roads, pipe: pipe, settings: s}, nil
}

// sendTo sends one request to a server with the headers given and reads the answer.
func sendTo(t *testing.T, base, method, path string, headers map[string]string, body []byte) reply {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), method, base+path, bytes.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(answer.Body)
	got := reply{status: answer.StatusCode, header: answer.Header, body: string(raw)}
	var coded struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(raw, &coded) == nil {
		got.code = coded.Code
	}
	return got
}

// resourcesOf reads the resources of a location answer.
func resourcesOf(t *testing.T, got reply) []location.Resource {
	t.Helper()
	var answer location.Answer
	if err := json.Unmarshal([]byte(got.body), &answer); err != nil {
		t.Fatalf("the location answer %s does not read: %v", got.body, err)
	}
	return answer.Resources
}

// hasResource says whether resources name kind with name.
func hasResource(resources []location.Resource, kind, name string) bool {
	for _, one := range resources {
		if one.Kind == kind && one.Name == name {
			return true
		}
	}
	return false
}

// @obligation AC-90
// TestAC90ASignedLocationCallCreatesAndAttachesThroughTheMountedMux proves the location gate's success path on the
// public mux the real wiring builds, with a location driver bound: a location request a policy key signed is answered
// 201 with the location named, an attach is answered 201 with the secrets path and the AWS resource names and never
// an ARN, the driver is asked for the environment of the company set, and the audit file holds a record of each.
func TestAC90ASignedLocationCallCreatesAndAttachesThroughTheMountedMux(t *testing.T) {
	r := newUnblockRig(t, nil)
	driver := &placeDriver{}
	server := drivenMux(t, r, driver)
	headers := map[string]string{typeHeader: dsse.BundleMediaType}
	created := sendTo(t, server.URL, http.MethodPut, locationPath, headers,
		bundleOf(dsse.PayloadTypeLocationRequest, locationRequestWith(t, "Zx8q2v7mF0xYp3LkT9wZcrea"), r.one))
	if created.status != http.StatusCreated || !hasResource(resourcesOf(t, created), location.KindLocation, placeName) {
		t.Fatalf("the location call answered %d %s", created.status, created.body)
	}
	attached := sendTo(t, server.URL, http.MethodPut, locationPath+"/environments/"+stagingEnv, headers,
		bundleOf(dsse.PayloadTypeLocationRequest, locationRequestWith(t, "Zx8q2v7mF0xYp3LkT9wZatta"), r.one))
	checkAttached(t, attached, driver)
	audit := auditOf(t, r.dir)
	for _, event := range []string{location.EventLocationCreated, location.EventEnvironmentAttached} {
		if !strings.Contains(audit, `"event":"`+event+`"`) || !strings.Contains(audit, `"key_id":"`+r.one.id+`"`) {
			t.Fatalf("the audit file has no %s record by the signing key: %s", event, audit)
		}
	}
}

// checkAttached fails unless the attach answered 201 with the secrets path and the AWS names and no ARN, and the
// driver was asked once for staging of the company set.
func checkAttached(t *testing.T, attached reply, driver *placeDriver) {
	t.Helper()
	resources := resourcesOf(t, attached)
	id := awsdriver.EnvironmentID(drivers.LocationRef{ID: testPlaceID}, drivers.Environment{
		Name: stagingEnv, Company: placeCompany, Application: placeName,
	})
	if attached.status != http.StatusCreated || hasResource(resources, location.KindSecretsPath, "baori/"+stagingEnv) ||
		!hasResource(resources, location.KindSecretsPath, "baori/"+id) ||
		!hasResource(resources, "front-desk", id+"-desk") || strings.Contains(attached.body, "arn:") {
		t.Fatalf("the attach answered %d %s", attached.status, attached.body)
	}
	driver.mu.Lock()
	defer driver.mu.Unlock()
	if len(driver.attached) != 1 || driver.attached[0].Company != placeCompany ||
		driver.attached[0].Name != stagingEnv || driver.attached[0].Application != placeName {
		t.Fatalf("the driver was asked to attach %+v", driver.attached)
	}
}

// @obligation AC-47
func TestAC47TwoLocationsEachAnswerTheirOwnRealSecretsPath(t *testing.T) {
	r := newUnblockRig(t, nil)
	driver := &placeDriver{}
	server := drivenMux(t, r, driver)
	paths := map[string]string{}
	for at, place := range []string{placeName, "eu-other"} {
		got := sendTo(t, server.URL, http.MethodPut, "/_baori/v1/locations/"+place+"/environments/"+stagingEnv,
			map[string]string{typeHeader: dsse.BundleMediaType}, bundleOf(dsse.PayloadTypeLocationRequest,
				locationRequestAt(t, place, "Zx8q2v7mF0xYp3LkT9wZtwo"+string(rune('a'+at))), r.one))
		if got.status != http.StatusCreated {
			t.Fatalf("AC-47 attaching %s answered %d %s", place, got.status, got.body)
		}
		for _, one := range resourcesOf(t, got) {
			if one.Kind == location.KindSecretsPath {
				paths[place] += one.Name
			}
		}
		id := awsdriver.EnvironmentID(drivers.LocationRef{ID: testPlaceID}, driver.attached[at])
		if paths[place] != "baori/"+id {
			t.Errorf("AC-47 %s answered the secrets path %q, want baori/%s alone", place, paths[place], id)
		}
	}
	if paths[placeName] == paths["eu-other"] {
		t.Errorf("AC-47 both locations answered %q", paths[placeName])
	}
}

// wiredPasskey is a software ES256 authenticator for the rig's origin: it registers through the enrol page with an
// enrol code and answers challenges as a browser passkey would.
type wiredPasskey struct {
	key     *ecdsa.PrivateKey
	id      []byte
	counter uint32
}
