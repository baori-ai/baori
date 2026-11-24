//go:build dockerproofs

package emulator_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	probe "github.com/baori-ai/baori/runtime/internal/drivers/aws/sandbox"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/stream/wsclient"
)

// The emulator's A4 run: short ceilings, since Floci enforces no idle or connection limit, and the frame search bounds
// of the sandbox test.
const (
	emulatorIdle      = 3 * time.Second
	emulatorLifetime  = 4 * time.Second
	emulatorKeepalive = time.Second
	emulatorSettle    = 2 * time.Second
	frameLow          = 1 << 10
	frameHigh         = 256 << 10
	frameStep         = 1 << 10
)

// TestA4ProbesRunAgainstADeployedEnvironmentsWebSocketAPI deploys an environment as acceptance 13 does, finds its
// WebSocket API by the driver's name, dials it through the emulator's /ws/<api>/<stage> address and runs the three A4
// probes. It proves the client and the probes on a real deployment path; Floci enforces none of the AWS limits, so
// the idle and connection watches end open at their ceilings and the frame search reports what the emulator takes.
func TestA4ProbesRunAgainstADeployedEnvironmentsWebSocketAPI(t *testing.T) {
	p := needEmulator(t)
	local := os.Getenv(imageKey)
	if local == "" {
		local = "baori-runtime"
	}
	repository, digest := p.push(t, local, "acme/socket"+suffix())
	signer := drivertest.NewSigner(t)
	made, environment := p.setUp(t, signer, repository+":proof")
	if _, err := made.Deploy(t.Context(), environment, signer.Image(t, repository, digest)); err != nil {
		t.Fatalf("the signed deploy: %v", err)
	}
	api, found, err := apigw.Client{Call: p.client(apigw.Service)}.Find(t.Context(), environment.ID+"-socket",
		apigw.WebSocket)
	if err != nil || !found {
		t.Fatalf("the environment's WebSocket API is not there: %v", err)
	}
	address := "ws://" + strings.TrimPrefix(p.endpoint, "http://") + "/ws/" + api.ID + "/" + apigw.Stage
	runProbes(t, func(ctx context.Context) (*wsclient.Conn, error) { return wsclient.Dial(ctx, address, nil) })
}

// runProbes runs the three A4 probes with the emulator's ceilings and checks what Floci answers.
func runProbes(t *testing.T, dial probe.Dial) {
	t.Helper()
	idle, err := probe.IdleTime(t.Context(), dial, emulatorIdle)
	if err != nil || !idle.Open {
		t.Fatalf("the idle watch gave %v %v", idle, err)
	}
	lived, err := probe.Lifetime(t.Context(), dial, emulatorKeepalive, emulatorLifetime)
	if err != nil || !lived.Open {
		t.Fatalf("the kept-alive watch gave %v %v", lived, err)
	}
	frames, err := probe.LargestFrame(t.Context(), dial, frameLow, frameHigh, frameStep, emulatorSettle)
	if err != nil || frames.Accepted < frameLow {
		t.Fatalf("the frame search gave %+v %v", frames, err)
	}
	t.Logf("A4 emulator idle connection %s; kept-alive connection %s; largest frame: %s", idle, lived, frames)
}
