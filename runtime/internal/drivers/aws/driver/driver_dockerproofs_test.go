//go:build dockerproofs

package driver_test

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// emulatorKey names the layer 2 emulator's address, set once docker/compose.aws.yaml is up.
const emulatorKey = "BAORI_TEST_AWS_EMULATOR"

// TestAwsDriverPassesDrivertestOnTheEmulator runs the driver contract on the emulator as the customer's account. The
// emulator keeps each account's IAM apart by a 12-digit access key id, so the customer signs with the account as the
// key, and the account holds the baori-boundary policy, the same one baori awspolicy --boundary prints, that the
// customer creates before the first deploy. The emulator signs the customer in as the root user, which the boundary
// check accepts without a probe, so the proof shows each location role made with the boundary attached rather than
// the grant check.
//
// @obligation AC-69
func TestAwsDriverPassesDrivertestOnTheEmulator(t *testing.T) {
	endpoint := os.Getenv(emulatorKey)
	if endpoint == "" {
		t.Fatal(emulatorKey + " is not set; bring up docker/compose.aws.yaml to run this proof")
	}
	read := envKeyed(endpoint, account)
	identity := iamOn(t, read)
	document, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatalf("the boundary policy: %v", err)
	}
	_, err = iamAsk(t, identity, url.Values{
		"Action": {"CreatePolicy"}, "PolicyName": {driver.BoundaryName}, "PolicyDocument": {document},
	})
	if err != nil && !call.Is(err, "EntityAlreadyExists") {
		t.Fatalf("creating the %s policy on the emulator: %v", driver.BoundaryName, err)
	}
	drivertest.Run(t, func(t drivertest.T) drivertest.Setup {
		trusted := drivertest.NewSigner(t)
		suffix := make([]byte, 3)
		_, _ = rand.Read(suffix)
		return newHarnessOn(t, read, trusted, nil).setup(t, trusted, "acme"+hex.EncodeToString(suffix))
	})
	for _, kind := range []string{driver.RoleRuntime, driver.RoleScheduler} {
		name := "baori-" + kind + "-" + region
		answer, err := iamAsk(t, identity, url.Values{"Action": {"GetRole"}, "RoleName": {name}})
		var role struct {
			Boundary string `xml:"GetRoleResult>Role>PermissionsBoundary>PermissionsBoundaryArn"`
		}
		if err == nil {
			err = xml.Unmarshal(answer, &role)
		}
		if err != nil || role.Boundary != driver.BoundaryARN(account) {
			t.Errorf("the role %s has the boundary %q (%v), want %s", name, role.Boundary, err, driver.BoundaryARN(account))
		}
	}
}

// iamOn is an IAM client signing with the customer's credentials from read.
func iamOn(t *testing.T, read func(string) string) *call.Client {
	t.Helper()
	credentials, err := call.Source(source, read)
	if err != nil {
		t.Fatalf("the customer's credentials: %v", err)
	}
	return &call.Client{
		Settings: aws.From(read, region), Host: lambda.IAMService, Service: lambda.IAMService,
		Global: lambda.IAMGlobal, Credentials: credentials,
	}
}

// iamAsk sends one IAM query and gives the answer's body.
func iamAsk(t *testing.T, client *call.Client, form url.Values) ([]byte, error) {
	t.Helper()
	form.Set("Version", "2010-05-08")
	answer, err := client.Do(t.Context(), call.Request{
		Method: http.MethodPost, Path: "/", Body: []byte(form.Encode()),
		Header: http.Header{"Content-Type": {"application/x-www-form-urlencoded; charset=utf-8"}},
	})
	return answer.Body, err
}
