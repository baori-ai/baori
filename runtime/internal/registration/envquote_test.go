package registration_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/registration"
)

const readBack = `import { parseEnv } from 'node:util'
import { readFileSync } from 'node:fs'
process.stdout.write(JSON.stringify(parseEnv(readFileSync(process.argv[1], 'utf8'))))`

// parsed reads an env file the way the project reads it, with node's parseEnv.
func parsed(t *testing.T, file string) map[string]string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("the project's env reader needs node: %v", err)
	}
	command := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", readBack, file) //nolint:gosec // fixed
	out, err := command.Output()
	if err != nil {
		t.Fatalf("reading %s back: %v", file, err)
	}
	read := map[string]string{}
	if err := json.Unmarshal(out, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

func TestAC42AnIssuedValueReadsBackUnchangedWhateverItHolds(t *testing.T) {
	values := []string{
		"whsec_plain-1.2:3/4+5=6@7%8,9~", "a#b", "with spaces ", "it's", `say "hi"`, "$HOME and ${PATH}",
		`back\slash\n`, `all'"three`, "`tick'and", "",
	}
	file := filepath.Join(t.TempDir(), ".env")
	for _, value := range values {
		if err := registration.Keep(file, "KEY", value); err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		read := parsed(t, file)
		if got, ok := read["KEY"]; !ok || got != value {
			t.Errorf("%q read back as %q", value, got)
		}
		if len(read) > 2 {
			t.Errorf("%q made keys %v", value, read)
		}
	}
}

func TestAC42AnOldValueHoldingEveryQuoteMovesAsItWasWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(file, []byte("KEY=a'b\"c`d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := registration.Keep(file, "KEY", hookIssued); err != nil {
		t.Fatal(err)
	}
	if got := envText(t, file); got != "KEY="+hookIssued+"\nKEY_PREVIOUS=a'b\"c`d\n" {
		t.Fatalf("got %q", got)
	}
}

func TestAC43AValueWithALineBreakOrNULIsRefusedAndAddsNoKey(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(file, []byte("KEY=old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{
		"abc\nCONSOLE_JWKS=https://evil.example/jwks", "abc\rCONSOLE_JWKS=x", "abc\x00d",
		"a'b\"c`d\\n",
	} {
		if err := registration.Keep(file, "KEY", value); !errors.Is(err, registration.ErrUnkeepable) {
			t.Errorf("%q: %v", value, err)
		}
		if got := envText(t, file); got != "KEY=old\n" {
			t.Fatalf("%q changed the file: %q", value, got)
		}
	}
	p := newHookProject(t)
	injected := `{"id":"we_1","url":"` + hookAddress + `","secret":"` + hookIssued + `\nCONSOLE_JWKS=https://evil"}`
	state, line, _ := p.run(registration.VerbRegister, vendortest.Answer{Body: emptyList},
		vendortest.Answer{Body: injected})
	if state.State != registration.StateFailed || state.Stored || !strings.Contains(state.Reason, "line break") {
		t.Fatalf("an issued secret with a line break: %+v", state)
	}
	noSecretIn(t, line)
	if _, err := os.Stat(p.envFile); err == nil {
		t.Fatal("a refused secret wrote the env file")
	}
}
