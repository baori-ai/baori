package eventbridge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAC88TheDriverIsProvenOnTheEmulatorAndItsUnitTestsStayInProcess pins RL-0671 closed: the layer 2 emulator proof
// TestB9aWakesFireWithProcessStopped re-checks the host, the signing name, the scheduled-time attribute, a near at()
// and the missing checksum header under dockerproofs, and this package's own tests still reach no scheduler outside
// the test process.
func TestAC88TheDriverIsProvenOnTheEmulatorAndItsUnitTestsStayInProcess(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "_test.go") && entry.Name() != "pin_test.go" {
			staysInProcess(t, entry.Name())
		}
	}
	proof, err := os.ReadFile("../../drivers/aws/emulator/emulator_dockerproofs_test.go")
	if err != nil || !strings.Contains(string(proof), "func TestB9aWakesFireWithProcessStopped(") {
		t.Errorf("the emulator proof of the wakes is gone: %v", err)
	}
	entry, err := os.ReadFile("../../../../docs/instructions/tech-debt/TD-01M7Q563087HZDPZGJWHX7WNF8.md")
	if err != nil || !strings.Contains(string(entry), `status: "closed"`) {
		t.Errorf("RL-0671 is not closed: %v", err)
	}
}

// staysInProcess fails when a test file of the driver reaches a scheduler outside the test process.
func staysInProcess(t *testing.T, name string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(name))
	if err != nil {
		t.Fatal(err)
	}
	for _, outside := range []string{`Endpoint: "http`, "BAORI_DRIVERS_AWS_ENDPOINT", "localstack", "Getenv"} {
		if strings.Contains(string(data), outside) {
			t.Errorf("%s reaches %s, beyond the in-process fake; the emulator proof lives under dockerproofs", name,
				outside)
		}
	}
}
