//go:build dockerproofs

package emulator_test

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// refusingGroups answers 403 to every schedule group create and passes every other call to the emulator, so an
// attach fails at its last step after the function and both APIs are made, as the real-AWS sandbox attach did.
type refusingGroups struct{}

func (refusingGroups) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/schedule-groups/") {
		return &http.Response{
			StatusCode: http.StatusForbidden, Request: request, Header: http.Header{},
			Body: io.NopCloser(strings.NewReader(`{"__type":"AccessDeniedException"}`)),
		}, nil
	}
	return http.DefaultTransport.RoundTrip(request)
}

func TestRemoveCleansUpAPartWayAttachOnTheEmulatorAndRunsAgain(t *testing.T) {
	p := needEmulator(t)
	local := os.Getenv(imageKey)
	if local == "" {
		local = "baori-runtime"
	}
	repository, _ := p.push(t, local, "acme/partway"+suffix())
	signer := drivertest.NewSigner(t)
	environment := attachRefusedAtGroup(t, p, signer, repository+":proof")
	functions := lambda.Client{Call: p.client(lambda.Service)}
	gateway := apigw.Client{Call: p.client(apigw.Service)}
	if running := pieces(t, functions, gateway, environment.ID); len(running) != 3 {
		t.Fatalf("the part-way attach left %v, want the function and both APIs", running)
	}
	p.env[driver.KeyBaseImage] = repository + ":proof"
	made, err := driver.ForDeploy(p.read, signer.Public(), "env:CUSTOMER_")
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"first", "second"} {
		if _, err := made.Remove(t.Context(), environment); err != nil {
			t.Fatalf("the %s Remove: %v", run, err)
		}
		if running := pieces(t, functions, gateway, environment.ID); len(running) != 0 {
			t.Fatalf("after the %s Remove %v still run, want nothing", run, running)
		}
	}
}

// attachRefusedAtGroup attaches an environment through a transport that refuses the schedule group, and gives the
// reference the failed attach returned.
func attachRefusedAtGroup(t *testing.T, p proof, signer *drivertest.Signer, base string) drivers.EnvironmentRef {
	t.Helper()
	failing, err := driver.New(driver.Config{
		Env: p.read, Credentials: drivers.Credentials{Source: "env:CUSTOMER_"}, Key: signer.Public(),
		BaseImage: base, HTTP: &http.Client{Transport: refusingGroups{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	location, err := failing.CreateLocation(t.Context(), drivers.Location{Account: account, Region: region})
	if err != nil {
		t.Fatalf("CreateLocation: %v", err)
	}
	environment, err := failing.AttachEnvironment(t.Context(), location, drivers.Environment{
		Name: "partway", Company: "acme" + suffix(),
	})
	if err == nil || environment.ID == "" {
		t.Fatalf("the attach gave %+v %v, want its reference with the refused schedule group", environment, err)
	}
	return environment
}

// pieces lists the environment's running pieces the emulator holds: its function and each of its two APIs.
func pieces(t *testing.T, functions lambda.Client, gateway apigw.Client, id string) []string {
	t.Helper()
	running := []string{}
	if _, found, err := functions.Get(t.Context(), id); err != nil || found {
		running = append(running, "function")
	}
	for _, door := range []struct{ name, protocol string }{{id + "-door", apigw.HTTP}, {id + "-socket", apigw.WebSocket}} {
		if _, found, err := gateway.Find(t.Context(), door.name, door.protocol); err != nil || found {
			running = append(running, door.name)
		}
	}
	return running
}
