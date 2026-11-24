//go:build dockerproofs

package emulator_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// @obligation AC-62
//
//nolint:gocyclo // one scenario, read top to bottom
func TestDeployTargetAwsAcceptance13(t *testing.T) {
	p := needEmulator(t)
	local := os.Getenv(imageKey)
	if local == "" {
		local = "baori-runtime"
	}
	repository, digest := p.push(t, local, "acme/agent"+suffix())
	signer := drivertest.NewSigner(t)
	made, environment := p.setUp(t, signer, repository+":proof")
	unsigned := signer.Image(t, repository, digest)
	unsigned.Signature = nil
	if _, err := made.Deploy(t.Context(), environment, unsigned); !errors.Is(err, imagesig.ErrUnsigned) {
		t.Fatalf("an unsigned image gave %v", err)
	}
	if health, _ := made.Health(t.Context(), environment); health.Code != driver.HealthNotDeployed {
		t.Fatalf("after a refused image the environment reads %s", health.Code)
	}
	release, err := made.Deploy(t.Context(), environment, signer.Image(t, repository, digest))
	if err != nil || release.Digest != digest {
		t.Fatalf("the signed deploy gave %+v %v", release, err)
	}
	function, found, err := lambda.Client{Call: p.client(lambda.Service)}.Get(t.Context(), environment.ID)
	if err != nil || !found || function.InVPC() || function.ImageURI != repository+"@"+digest {
		t.Fatalf("the function is %+v %v, want the signed image outside any VPC", function, err)
	}
	door, found, err := apigw.Client{Call: p.client(apigw.Service)}.Find(t.Context(), environment.ID+"-door", apigw.HTTP)
	if err != nil || !found {
		t.Fatalf("the front door is not there: %v", err)
	}
	answer := ""
	poll(t, 2*time.Minute, "the guard's own answer through the front door", func() bool {
		answer = get(t, p.endpoint+"/_aws/execute-api/"+door.ID+"/api/runs")
		return answer != "" && !strings.Contains(answer, `"answered":true`) && !strings.Contains(answer, `"guard":"started"`)
	})
	if health, _ := made.Health(t.Context(), environment); health.Code != driver.HealthLive {
		t.Fatalf("the deployed environment reads %s", health.Code)
	}
}

// echoBootstrap is a Lambda custom runtime that writes each event it is invoked with to its log and answers it, so
// the proof reads what the scheduler delivered with no Baori process running anywhere.
const echoBootstrap = `#!/bin/bash
api="http://${AWS_LAMBDA_RUNTIME_API}/2018-06-01/runtime/invocation"
while true; do
  headers=$(mktemp)
  event=$(curl -sS -D "$headers" "$api/next")
  id=$(sed -n 's/^[Ll]ambda-[Rr]untime-[Aa]ws-[Rr]equest-[Ii]d: *\([^[:space:]]*\).*/\1/p' "$headers")
  echo "baori-wake-event $event" >&2
  curl -sS -X POST "$api/$id/response" -d "$event" >/dev/null
done
`

func echoImage(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	write := func(name, text string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("bootstrap", echoBootstrap, 0o755)
	write("Dockerfile", "FROM public.ecr.aws/lambda/provided:al2023\nCOPY bootstrap /var/runtime/bootstrap\n"+
		"CMD [\"handler\"]\n", 0o600)
	run(t, "docker", "build", "-q", "-t", "baori-wake-echo:proof", folder)
	return "baori-wake-echo:proof"
}

// delivered reads every wake the scheduler delivered to the function, from its log.
func (p proof) delivered(t *testing.T, function string) map[string]wakes.Wake {
	t.Helper()
	var page struct {
		Events []struct {
			Message string `json:"message"`
		} `json:"events"`
	}
	_ = p.client("logs").JSON(t.Context(), "1.1", "Logs_20140328.FilterLogEvents",
		map[string]string{"logGroupName": "/aws/lambda/" + function}, &page)
	found := map[string]wakes.Wake{}
	for _, event := range page.Events {
		_, payload, ok := strings.Cut(event.Message, "baori-wake-event ")
		if wake, err := wakes.Parse([]byte(strings.TrimSpace(payload))); ok && err == nil {
			found[wake.Name] = wake
		}
	}
	return found
}

// @obligation AC-63
func TestB9aWakesFireWithProcessStopped(t *testing.T) {
	p := needEmulator(t)
	repository, digest := p.push(t, echoImage(t), "acme/wake-echo"+suffix())
	signer := drivertest.NewSigner(t)
	made, environment := p.setUp(t, signer, repository+":proof")
	if _, err := made.Deploy(t.Context(), environment, signer.Image(t, repository, digest)); err != nil {
		t.Fatalf("deploying the target: %v", err)
	}
	expiry := wakes.ForApproval(store.Approval{ID: "appr-" + suffix(), ExpiresAt: time.Now().UTC()})[0]
	agent := wakes.RouteName(entries.Route{Kind: "schedule", Agent: "refunds", Address: "every-minute"})
	sync := wakes.RouteName(entries.Route{Kind: "sync", Set: "handbook", Address: "every-minute"})
	armed := []drivers.Wake{
		{ID: expiry.Name, Kind: drivers.WakeOnce, Target: "run-1", At: expiry.At},
		{ID: agent, Kind: drivers.WakeEvery, Target: "refunds", At: time.Now(), Every: time.Minute},
		{ID: sync, Kind: drivers.WakeEvery, Target: "handbook", At: time.Now(), Every: time.Minute},
	}
	for _, wake := range append(armed, armed[0]) {
		if err := made.Schedule(t.Context(), environment, wake); err != nil {
			t.Fatalf("arming %s: %v", wake.ID, err)
		}
	}
	var fired map[string]wakes.Wake
	poll(t, 3*time.Minute, "the approval expiry, the agent schedule and the sync firing", func() bool {
		fired = p.delivered(t, environment.ID)
		return len(fired) >= len(armed) && fired[expiry.Name].Kind == wakes.KindSweep &&
			fired[agent].Kind == wakes.KindRoute && fired[sync].Kind == wakes.KindRoute
	})
	for _, wake := range armed {
		if fired[wake.ID].At.IsZero() || fired[wake.ID].At.Location() != time.UTC {
			t.Fatalf("the wake %s fired at %v, not an RFC 3339 UTC instant", wake.ID, fired[wake.ID].At)
		}
	}
}
