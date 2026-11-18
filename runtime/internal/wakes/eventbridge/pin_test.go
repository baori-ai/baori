package eventbridge_test

import (
	"os"
	"strings"
	"testing"
)

// TestAC88TheDriverIsProvenOnlyAgainstTheInProcessFake pins RL-0671: no test of this driver reaches a scheduler
// outside the test process until the layer 2 emulator re-checks the host, the signing name, the scheduled-time
// attribute, a past at() and the missing checksum header.
func TestAC88TheDriverIsProvenOnlyAgainstTheInProcessFake(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		data, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, outside := range []string{`Endpoint: "http`, "BAORI_DRIVERS_AWS_ENDPOINT", "localstack", "Getenv"} {
			if strings.Contains(string(data), outside) && entry.Name() != "pin_test.go" {
				t.Errorf("%s reaches %s, beyond the in-process fake; RL-0671 is closed only by the emulator proof",
					entry.Name(), outside)
			}
		}
	}
	data, err := os.ReadFile("../../../../docs/instructions/tech-debt/overview.md")
	if err != nil || !strings.Contains(string(data), "RL-0671") {
		t.Errorf("the tech debt overview does not hold RL-0671 open: %v", err)
	}
}
