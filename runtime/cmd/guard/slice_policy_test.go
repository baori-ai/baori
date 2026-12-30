package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const slicePolicyFlag = "--slice-policy="

func slicePolicyFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "slice-policy.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// startOf wires the guard as serve and wake both do and gives what it logged and why it did not start.
func startOf(t *testing.T, command, path string) (string, error) {
	t.Helper()
	parsed, err := parseCommand(command, []string{slicePolicyFlag + path, memoryFlag})
	if err != nil {
		t.Fatal(err)
	}
	opts := options(t)
	opts.SlicePolicy = parsed.SlicePolicy
	var log bytes.Buffer
	e, _, err := wire(context.Background(), serving{options: opts, logger: slog.New(slog.NewJSONHandler(&log, nil))})
	if err == nil {
		t.Cleanup(e.Close)
	}
	return log.String(), err
}

// @obligation AC-56
func TestAC56ServeAndWakeRefuseToStartOnADialOutOfBoundsNamingIt(t *testing.T) {
	bad := slicePolicyFile(t, `{"contract_version":"1","lanes":9}`)
	for _, command := range []string{serveCommand, wakeCommandName} {
		if _, err := startOf(t, command, bad); err == nil ||
			!strings.Contains(err.Error(), "lanes must be a whole number from 1 to 8") {
			t.Errorf("guard %s on nine lanes gave %v", command, err)
		}
	}
}

// @obligation AC-57
func TestAC57ServeAndWakeLogTheSameDialsAndTheDefaultWithNoFile(t *testing.T) {
	file := slicePolicyFile(t, `{"contract_version":"1","lanes":2,"checkpoint_seconds":30}`)
	missing := filepath.Join(t.TempDir(), "none.json")
	for _, command := range []string{serveCommand, wakeCommandName} {
		for path, want := range map[string]string{
			file: `"lanes":2,"checkpoint":30000000000`, missing: `"lanes":4,"checkpoint":60000000000`,
		} {
			if log, err := startOf(t, command, path); err != nil || !strings.Contains(log, want) {
				t.Errorf("guard %s gave %v and logged %q, want %s", command, err, log, want)
			}
		}
	}
}
