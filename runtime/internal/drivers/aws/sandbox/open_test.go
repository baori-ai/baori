//go:build awssandbox && awssandboxopen

package sandbox_test

import "testing"

// The open item no sandbox run can measure yet. It builds only under awssandboxopen beside awssandbox, so a configured
// sandbox account's run measures every other number and stays green, while this one stays recorded as open in
// docs/drivers/aws.md and fails, naming what is missing, when asked for.

// A4: the WebSocket limits need a WebSocket client the standard library does not have; the test stays open until
// the broadcaster's client is wired here.
func TestSandboxWebSocketLimits(t *testing.T) {
	configured(t)
	t.Fatal("A4 is open: measuring the idle and connection limits needs the WebSocket client of drivers/aws/broadcast")
}
