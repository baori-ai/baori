//go:build dockerproofs

package emulator_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// The settings the layer 2 proof reads, set once docker/compose.aws.yaml is up.
const (
	emulatorKey = "BAORI_TEST_AWS_EMULATOR"
	registryKey = "BAORI_TEST_IMAGE_REGISTRY"
	imageKey    = "BAORI_TEST_LAMBDA_IMAGE"
	region      = "us-east-1"
	account     = "000000000000"
)

type proof struct {
	endpoint string
	registry string
	env      map[string]string
}

func needEmulator(t *testing.T) proof {
	t.Helper()
	p := proof{endpoint: os.Getenv(emulatorKey), registry: os.Getenv(registryKey)}
	if p.endpoint == "" || p.registry == "" {
		t.Fatal(emulatorKey + " and " + registryKey + " are not set; bring up docker/compose.aws.yaml to run this proof")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is not installed")
	}
	p.env = map[string]string{
		aws.EndpointKey: p.endpoint, "AWS_REGION": region, "CUSTOMER_AWS_ACCESS_KEY_ID": "customer-key",
		"CUSTOMER_AWS_SECRET_ACCESS_KEY": "customer-secret",
	}
	p.createBoundary(t)
	return p
}

// createBoundary creates the baori-boundary policy in the emulator's account, the same policy baori awspolicy
// --boundary prints, as the customer does before the first deploy, counting one already there as made. The emulator
// signs the customer in as the root user, which the boundary check accepts without a probe, so the proofs show each
// location role made with the boundary attached rather than the grant check.
func (p proof) createBoundary(t *testing.T) {
	t.Helper()
	document, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatalf("the boundary policy: %v", err)
	}
	_, err = p.iamAsk(t, url.Values{
		"Action": {"CreatePolicy"}, "PolicyName": {driver.BoundaryName}, "PolicyDocument": {document},
	})
	if err != nil && !call.Is(err, "EntityAlreadyExists") {
		t.Fatalf("creating the %s policy on the emulator: %v", driver.BoundaryName, err)
	}
}

// iamAsk sends one IAM query to the emulator and gives the answer's body.
func (p proof) iamAsk(t *testing.T, form url.Values) ([]byte, error) {
	t.Helper()
	client := p.client(lambda.IAMService)
	client.Global = lambda.IAMGlobal
	form.Set("Version", "2010-05-08")
	answer, err := client.Do(t.Context(), call.Request{
		Method: http.MethodPost, Path: "/", Body: []byte(form.Encode()),
		Header: http.Header{"Content-Type": {"application/x-www-form-urlencoded; charset=utf-8"}},
	})
	return answer.Body, err
}

// requireBounded fails the proof unless each location role carries the baori-boundary policy as its boundary.
func (p proof) requireBounded(t *testing.T) {
	t.Helper()
	for _, kind := range []string{driver.RoleRuntime, driver.RoleScheduler} {
		name := "baori-" + kind + "-" + region
		answer, err := p.iamAsk(t, url.Values{"Action": {"GetRole"}, "RoleName": {name}})
		var role struct {
			Boundary string `xml:"GetRoleResult>Role>PermissionsBoundary>PermissionsBoundaryArn"`
		}
		if err == nil {
			err = xml.Unmarshal(answer, &role)
		}
		if err != nil || role.Boundary != driver.BoundaryARN(account) {
			t.Fatalf("the role %s has the boundary %q (%v), want %s", name, role.Boundary, err, driver.BoundaryARN(account))
		}
	}
}

func (p proof) read(key string) string { return p.env[key] }

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // docker, with arguments the proof builds
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// push puts a local image in the registry and gives the repository and the digest it is pulled by.
func (p proof) push(t *testing.T, local, name string) (string, string) {
	t.Helper()
	repository := p.registry + "/" + name
	run(t, "docker", "tag", local, repository+":proof")
	run(t, "docker", "push", "-q", repository+":proof")
	for _, held := range strings.Fields(run(t, "docker", "inspect", "--format",
		"{{range .RepoDigests}}{{.}} {{end}}", repository+":proof")) {
		if found, digest, ok := strings.Cut(held, "@"); ok && found == repository {
			return repository, digest
		}
	}
	t.Fatalf("the pushed image %s has no digest", repository)
	return "", ""
}

func suffix() string {
	raw := make([]byte, 3)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// setUp is the setup Egret creates through the gate: the location's roles and an attached environment, made with the
// customer's own credentials.
func (p proof) setUp(t *testing.T, signer *drivertest.Signer, base string) (*driver.Driver, drivers.EnvironmentRef) {
	t.Helper()
	p.env[driver.KeyBaseImage] = base
	made, err := driver.ForDeploy(p.read, signer.Public(), "env:CUSTOMER_")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := made.VerifyAccess(t.Context(), drivers.Credentials{Source: "env:CUSTOMER_"}); err != nil {
		t.Fatalf("the customer's credentials were refused: %v", err)
	}
	location, err := made.CreateLocation(t.Context(), drivers.Location{
		Account: account, Region: region,
		Tags: map[string]string{"baori.company": "acme"},
	})
	if err != nil {
		t.Fatalf("CreateLocation: %v", err)
	}
	p.requireBounded(t)
	wanted := drivers.Environment{Name: "production", Company: "acme" + suffix()}
	environment := drivers.EnvironmentRef{Location: location, ID: driver.EnvironmentID(location, wanted)}
	t.Cleanup(func() { removeAtEnd(t, made, environment) })
	if _, err := made.AttachEnvironment(t.Context(), location, wanted); err != nil {
		t.Fatalf("AttachEnvironment: %v", err)
	}
	return made, environment
}

// removeAtEnd removes the environment when the test ends, registered before the attach so a part-way attach is
// removed too, and fails the test when a piece still runs. These proofs run images that declare no store, which
// baori deploy refuses, so no guard in them can say which runs wait: the pieces go without that question, as the
// connector's do. The question itself is proved in cmd/deploy on an image with a store.
func removeAtEnd(t *testing.T, made *driver.Driver, environment drivers.EnvironmentRef) {
	t.Helper()
	if _, err := made.RemoveConnector(context.Background(), environment); err != nil {
		t.Errorf("removing %s at the end of the proof: %v", environment.ID, err)
	}
}

func (p proof) client(service string) *call.Client {
	return &call.Client{
		Settings: aws.From(p.read, region), Host: service, Service: service,
		Credentials: func(string) string { return "test" },
	}
}

// poll asks until ok answers true or the deadline passes, never sleeping a fixed time between a call and its check.
func poll(t *testing.T, deadline time.Duration, what string, ok func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for !ok() {
		select {
		case <-ctx.Done():
			t.Fatalf("%s did not happen within %v", what, deadline)
		case <-ticker.C:
		}
	}
}

func get(t *testing.T, address string) string {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return ""
	}
	defer func() { _ = answer.Body.Close() }()
	body, _ := io.ReadAll(answer.Body)
	return string(body)
}
