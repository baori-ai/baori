//go:build awssandbox

package sandbox_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	probe "github.com/baori-ai/baori/runtime/internal/drivers/aws/sandbox"
	"github.com/baori-ai/baori/runtime/internal/stream/wsclient"
)

// The A4 measure: how long past each documented limit a watch waits, and the frame search bounds. AWS documents a
// 10 minute idle limit, a 2 hour connection limit and a 32 KB frame within a 128 KB message.
const (
	idleCeiling     = broadcast.Idle + 5*time.Minute
	lifetimeCeiling = broadcast.MaxAge + 10*time.Minute
	frameLow        = 1 << 10
	frameHigh       = 256 << 10
	frameStep       = 256
	frameSettle     = 5 * time.Second
)

// socketSuffix ends the name the driver gives an environment's WebSocket API: <environment id>-socket.
const socketSuffix = "-socket"

// A4: the API Gateway WebSocket limits. TestSandboxWebSocketLimits deploys an environment, finds its WebSocket API
// and, at once, watches one idle connection, keeps a second alive with a message every broadcast.Heartbeat, and
// searches for the largest single frame the stage keeps a connection open after. It logs one A4 real-AWS line per
// number. A watch still open at its ceiling is logged as a lower bound. Run it with go test -timeout 3h; each ceiling
// is cut to the test deadline.
func TestSandboxWebSocketLimits(t *testing.T) {
	s := configured(t, deploying()...)
	_, environment := s.deployed(t)
	api, found, err := apigw.Client{Call: s.client(apigw.Service)}.Find(t.Context(), environment.ID+socketSuffix,
		apigw.WebSocket)
	if err != nil || !found {
		t.Fatalf("the environment's WebSocket API is not there: %v", err)
	}
	address := api.Endpoint + "/" + apigw.Stage
	dial := func(ctx context.Context) (*wsclient.Conn, error) { return wsclient.Dial(ctx, address, nil) }
	if conn, err := dial(t.Context()); err != nil {
		t.Fatalf("A4 real-AWS the stage refused a connection at %s: %v", address, err)
	} else {
		_ = conn.Close()
	}
	var wait sync.WaitGroup
	wait.Go(func() {
		idle, err := probe.IdleTime(t.Context(), dial, cut(t, idleCeiling))
		report(t, "idle connection", idle, err)
	})
	wait.Go(func() {
		lived, err := probe.Lifetime(t.Context(), dial, broadcast.Heartbeat, cut(t, lifetimeCeiling))
		report(t, "connection kept alive every "+broadcast.Heartbeat.String(), lived, err)
	})
	wait.Go(func() {
		frames, err := probe.LargestFrame(t.Context(), dial, frameLow, frameHigh, frameStep, frameSettle)
		if err != nil {
			t.Errorf("A4 real-AWS frame search: %v", err)
			return
		}
		t.Logf("A4 real-AWS largest frame: %s, searched %d to %d bytes in %d byte steps", frames, frameLow,
			frameHigh, frameStep)
	})
	wait.Wait()
}

// cut shortens a ceiling to end a minute before the test deadline.
func cut(t *testing.T, ceiling time.Duration) time.Duration {
	t.Helper()
	if until, ok := t.Deadline(); ok && time.Until(until)-time.Minute < ceiling {
		return time.Until(until) - time.Minute
	}
	return ceiling
}

func report(t *testing.T, what string, closed probe.Closed, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("A4 real-AWS %s: %v", what, err)
		return
	}
	t.Logf("A4 real-AWS %s %s", what, closed)
}
