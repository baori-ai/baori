package transit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
)

// startHelper is the environment switch that makes the test binary act as a starting guard.
const startHelper = "BAORI_TRANSIT_START_HELPER"

const listening = "listening"

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func built(defaults string) *debug.BuildInfo {
	return &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "-trimpath", Value: "true"}, {Key: "DefaultGODEBUG", Value: defaults},
	}}
}

// TestStartHelper is not a test of its own: run with the helper switch, it starts as the guard does, the check
// before anything listens, and exits non-zero with the check's sentence when it refuses.
func TestStartHelper(t *testing.T) {
	if os.Getenv(startHelper) != "1" {
		t.Skip("runs only as the start-up subprocess")
	}
	info, _ := debug.ReadBuildInfo()
	if err := Check(os.Getenv, info); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	var config net.ListenConfig
	listener, err := config.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err == nil {
		fmt.Println(listening)
		_ = listener.Close()
	}
	os.Exit(0)
}

func start(t *testing.T, godebug string) (int, string, string) {
	t.Helper()
	//nolint:gosec // the test binary itself
	command := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestStartHelper$")
	command.Env = append(os.Environ(), startHelper+"=1", "GODEBUG="+godebug)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("the start-up subprocess did not run: %v", err)
	}
	return command.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// AC-37: with GODEBUG=tlsmlkem=0 a starting guard exits non-zero before it listens, with one sentence naming the
// setting; without it the same start listens.
func TestAC37GODEBUGTlsmlkemOffStopsStartUpBeforeListening(t *testing.T) {
	code, stdout, stderr := start(t, "tlsmlkem=0")
	sentence := strings.TrimSpace(stderr)
	if code == 0 || strings.Contains(stdout, listening) {
		t.Fatalf("the guard started with tlsmlkem=0: exit %d, %q", code, stdout)
	}
	if !strings.Contains(sentence, "GODEBUG=tlsmlkem=0") || strings.Count(sentence, ". ") > 0 ||
		strings.Contains(sentence, "\n") {
		t.Errorf("not one sentence naming the setting: %q", sentence)
	}
	code, stdout, _ = start(t, "tlsmlkem=1")
	if code != 0 || !strings.Contains(stdout, listening) {
		t.Errorf("a clean start did not listen: exit %d, %q", code, stdout)
	}
}

// AC-37: every place GODEBUG is set is read: the environment, and the binary's DefaultGODEBUG that the go.mod godebug
// block and the //go:debug lines build in; the environment wins over the built-in default, as Go does.
func TestAC37CheckReadsEveryPlaceGODEBUGIsSet(t *testing.T) {
	cases := []struct {
		name     string
		env      string
		defaults string
		refused  string
	}{
		{"environment", "http2client=0, tlsmlkem=0", "", "in the environment"},
		{"go.mod or //go:debug", "", "panicnil=1,tlsmlkem=0", "built into this binary"},
		{"environment turns it back on", "tlsmlkem=1", "tlsmlkem=0", ""},
		{"environment last entry wins", "tlsmlkem=0,tlsmlkem=1", "", ""},
		{"other settings", "tlssecpmlkem=0,tls10server=1", "x509sha1=1", ""},
		{"nothing set", "", "", ""},
	}
	for _, c := range cases {
		err := Check(env(map[string]string{"GODEBUG": c.env}), built(c.defaults))
		switch {
		case c.refused == "" && err != nil:
			t.Errorf("%s: refused %v", c.name, err)
		case c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused) ||
			!strings.Contains(err.Error(), "GODEBUG=tlsmlkem=0")):
			t.Errorf("%s: want a refusal naming GODEBUG=tlsmlkem=0 %s, got %v", c.name, c.refused, err)
		}
	}
	if err := Check(nil, nil); err != nil {
		t.Errorf("no environment and no build info: %v", err)
	}
}

func TestCheckRefusesAKeyExchangeItCannotGuard(t *testing.T) {
	if err := check("x25519", env(nil), nil); err == nil || !strings.Contains(err.Error(), "x25519") {
		t.Errorf("an unknown key exchange passed: %v", err)
	}
}
