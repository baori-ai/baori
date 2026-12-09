package location

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	awscall "github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The connector's own key, which must never sign anything but the AssumeRole call.
const connectorKey = "AKIACONNECTOROWN"

// sts is a local STS that refuses while refusing is set and otherwise hands out numbered temporary credentials.
type sts struct {
	mu       sync.Mutex
	calls    int
	refusing bool
}

func (s *sts) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.calls++
	n, refusing := s.calls, s.refusing
	s.mu.Unlock()
	if refusing {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `<ErrorResponse><Error><Type>Sender</Type><Code>AccessDenied</Code>`+
			`<Message>not authorized to perform sts:AssumeRole</Message></Error><RequestId>r</RequestId></ErrorResponse>`)
		return
	}
	_, _ = fmt.Fprintf(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIA%d</AccessKeyId>`+
		`<SecretAccessKey>secret</SecretAccessKey><SessionToken>token</SessionToken>`+
		`<Expiration>2026-12-08T12:15:00Z</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`, n)
}

func (s *sts) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// gateDriver is the driver the role's credentials build: the fake create and attach, and the recording Deploy.
type gateDriver struct {
	*fakeDriver
	deploy *deployDriver
}

func (g gateDriver) Deploy(ctx context.Context, ref drivers.EnvironmentRef, img drivers.ImageRef,
) (drivers.Release, error) {
	return g.deploy.Deploy(ctx, ref, img)
}

// roleWiring is DriverFor as the connector binds it for AWS: the customer's role is assumed for each call and the
// driver is built from the credentials that call got; errs and keys keep what each call saw.
type roleWiring struct {
	role   assume.Role
	driver drivers.Driver
	mu     sync.Mutex
	errs   []error
	keys   []string
}

func (r *roleWiring) driverFor(ctx context.Context, p Place) (drivers.Driver, error) {
	env, err := r.role.Credentials(ctx, p.Region, p.Location)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.errs = append(r.errs, err)
		return nil, err
	}
	r.keys = append(r.keys, env(awscall.KeyAccess))
	return r.driver, nil
}

func newRoleWiring(t *testing.T, arn string) (*roleWiring, *sts) {
	t.Helper()
	fake := &sts{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	env := map[string]string{aws.EndpointKey: server.URL, awscall.KeyAccess: connectorKey, awscall.KeySecret: "own-secret"}
	return &roleWiring{role: assume.Role{
		ARN: arn, ExternalID: "customer-external-id-7", Env: func(key string) string { return env[key] },
	}}, fake
}

// @obligation AC-32
// AC-32: with no role ARN, create-location, attach-environment and deploy are refused with location-role-missing
// naming BAORI_LOCATION_ROLE_ARN; STS is never called and the driver over the connector's own credentials never runs.
func TestAC32NoRoleARNRefusesEveryGateCallWithLocationRoleMissing(t *testing.T) {
	wiring, fake := newRoleWiring(t, "")
	r := newDeployRig(t, wiring.driverFor)
	built := &fakeDriver{}
	wiring.driver = gateDriver{fakeDriver: built, deploy: r.deploy}
	r.rig.send(t, locations+place, r.w.bundle(t, person, request(nonce(1)))).is(t, http.StatusForbidden,
		chain.CodeLocationRoleMissing)
	r.rig.send(t, attachPath+staging, r.w.bundle(t, person, request(nonce(2)))).is(t, http.StatusForbidden,
		chain.CodeLocationRoleMissing)
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusForbidden, chain.CodeLocationRoleMissing)
	r.recorder.has(t, staging, release(1), chain.CodeLocationRoleMissing)
	if fake.count() != 0 || built.calls() != 0 || len(r.deploy.images) != 0 || r.driver.calls() != 0 {
		t.Fatal("a gate call with no role reached STS or a driver")
	}
	for _, err := range wiring.errs {
		if !errors.Is(err, assume.ErrMissing) || !strings.Contains(err.Error(), assume.KeyRoleARN) {
			t.Fatalf("the refusal %q does not name %s", err, assume.KeyRoleARN)
		}
	}
	if len(wiring.errs) != 3 {
		t.Fatalf("%d gate calls asked for the role, want 3", len(wiring.errs))
	}
}

// @obligation AC-33
// AC-33: a role STS will not assume refuses the gate call at once with location-role-refused after one AssumeRole
// request, lists it in refused_releases, and latches nothing: the next call assumes the role again and deploys with
// that call's own temporary credentials, never the connector's.
func TestAC33ARoleThatCannotBeAssumedIsRefusedAtOnceAndTheNextCallAssumesAgain(t *testing.T) {
	wiring, fake := newRoleWiring(t, "arn:aws:iam::123456789012:role/baori-gate")
	fake.refusing = true
	r := newDeployRig(t, wiring.driverFor)
	built := &fakeDriver{}
	wiring.driver = gateDriver{fakeDriver: built, deploy: r.deploy}
	r.send(t, stagingPath, r.upload(t, 1, 1)).is(t, http.StatusForbidden, chain.CodeLocationRoleRefused)
	if fake.count() != 1 || len(r.deploy.images) != 0 {
		t.Fatalf("a refused role was asked %d times and deployed %d times, want once and never", fake.count(),
			len(r.deploy.images))
	}
	r.recorder.has(t, staging, release(1), chain.CodeLocationRoleRefused)
	r.rig.send(t, attachPath+staging, r.w.bundle(t, person, request(nonce(3)))).is(t, http.StatusForbidden,
		chain.CodeLocationRoleRefused)
	fake.mu.Lock()
	fake.refusing = false
	fake.mu.Unlock()
	r.send(t, stagingPath, r.upload(t, 1, 2)).is(t, http.StatusCreated, "")
	r.rig.send(t, attachPath+staging, r.w.bundle(t, person, request(nonce(3)))).is(t, http.StatusCreated, "")
	if fake.count() != 4 || len(r.deploy.images) != 1 || built.calls() != 2 || r.driver.calls() != 0 {
		t.Fatalf("STS saw %d calls and Deploy ran %d times, want 4 and once", fake.count(), len(r.deploy.images))
	}
	for _, key := range wiring.keys {
		if key == connectorKey || !strings.HasPrefix(key, "ASIA") {
			t.Fatalf("a driver was built from %q, not the call's own temporary credentials", key)
		}
	}
}

// @obligation AC-32
// AC-32: a driver error that is not about the role is location-driver-failed, and no driver at all fails closed.
func TestAC32ADriverThatCannotBeBuiltForAnotherReasonIsADriverFailure(t *testing.T) {
	if got := driverCode(errors.New("no region")); got != chain.CodeLocationDriverFailed {
		t.Fatalf("a driver error answered %q", got)
	}
	if _, err := (Options{}).driverFor(context.Background(), Place{}); !errors.Is(err, errNoDriver) {
		t.Fatalf("no driver answered %v", err)
	}
}

// roleRegion is the region the role tests' location is in.
const roleRegion = "eu-west-1"

// countingGate admits everything and counts the admissions it was asked for.
type countingGate struct{ admits int }

func (g *countingGate) Admit(context.Context, egret.DesiredState, []byte, []byte) error {
	g.admits++
	return nil
}

// @obligation AC-29
// TestAC29RoleDriverBuildsEachCallOverTheAssumedRoleAndGatesKeepOnePerEnvironment proves the connector's DriverFor
// assumes the role for every call and builds the driver over the temporary key, a refused role builds nothing, and
// the deploy route's release gate makes one gate per environment and keeps it.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC29RoleDriverBuildsEachCallOverTheAssumedRoleAndGatesKeepOnePerEnvironment(t *testing.T) {
	fake := &sts{}
	server := httptest.NewServer(fake)
	defer server.Close()
	env := map[string]string{aws.EndpointKey: server.URL, awscall.KeyAccess: connectorKey, awscall.KeySecret: "own"}
	role := assume.Role{
		ARN: "arn:aws:iam::123456789012:role/baori", ExternalID: "ext-1", Env: func(key string) string { return env[key] },
	}
	var keys []string
	driverFor := RoleDriver(role, func(env func(string) string) (drivers.Driver, error) {
		keys = append(keys, env(awscall.KeyAccess))
		return &fakeDriver{}, nil
	})
	place := Place{Location: "acme-prod", Account: "123456789012", Region: roleRegion}
	for range 2 {
		if driver, err := driverFor(t.Context(), place); err != nil || driver == nil {
			t.Fatalf("a granted role gave %v %v", driver, err)
		}
	}
	if fake.count() != 2 || strings.Join(keys, ",") != "ASIA1,ASIA2" {
		t.Fatalf("two calls asked STS %d times and built over %v", fake.count(), keys)
	}
	fake.mu.Lock()
	fake.refusing = true
	fake.mu.Unlock()
	if driver, err := driverFor(t.Context(), place); !errors.Is(err, assume.ErrRefused) || driver != nil ||
		len(keys) != 2 {
		t.Fatalf("a refused role gave %v %v", driver, err)
	}
	made := map[string]*countingGate{}
	gates := &Gates{Of: func(environment string) chain.ReleaseGate {
		made[environment] = &countingGate{}
		return made[environment]
	}}
	for _, environment := range []string{"staging", "production", "staging"} {
		if err := gates.Admit(t.Context(), egret.DesiredState{Environment: environment}, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(made) != 2 || made["staging"].admits != 2 || made["production"].admits != 1 {
		t.Fatalf("the gates made are %v", made)
	}
}
