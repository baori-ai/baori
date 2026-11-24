//go:build awssandbox && awssandboxopen

package sandbox_test

import "testing"

// The open items no sandbox run can measure yet. They build only under awssandboxopen beside awssandbox, so a
// configured sandbox account's run measures every other number and stays green, while these two stay recorded as
// open in docs/drivers/aws.md and fail, naming what is missing, when asked for.

// A8: response streaming through the function address up to the 15 minute ceiling.
func TestSandboxStreamingCeiling(t *testing.T) {
	configured(t, keyImage, keyPayload, keySignature, keyPublic)
	t.Fatal("A8 is open: the streaming address needs the runtime bootstrap to stream a run's answer")
}
