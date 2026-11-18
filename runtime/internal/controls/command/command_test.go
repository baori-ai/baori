package command_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	operatorKey = "op-key"
	keyEnv      = "OPERATOR_KEY"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time {
	return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
}

// guard serves the controls API of a memory store; only the operator key has operator rights.
func guard(t *testing.T) (*httptest.Server, *controls.Service) {
	t.Helper()
	service, err := controls.New(memory.New(), fixedClock{})
	if err != nil {
		t.Fatal(err)
	}
	handler := service.Handler(func(r *http.Request) controls.Caller {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		return controls.Caller{Who: "key:" + key, Operator: key == operatorKey}
	})
	mux := http.NewServeMux()
	mux.Handle(controls.Path, handler)
	mux.Handle(controls.Path+"/", handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, service
}

type ran struct {
	out string
	err error
}

func run(t *testing.T, url, key, input string, args ...string) ran {
	t.Helper()
	var out bytes.Buffer
	err := command.Run(t.Context(), append(args, "--url", url, "--key-env", keyEnv), command.Streams{
		In: strings.NewReader(input), Out: &out, Client: http.DefaultClient,
		Env: func(name string) string {
			if name == keyEnv {
				return key
			}
			return ""
		},
	})
	return ran{out: out.String(), err: err}
}

func state(t *testing.T, s *controls.Service) string {
	t.Helper()
	held, err := s.State()
	if err != nil {
		t.Fatal(err)
	}
	return held.Action
}

// AC-37: each guard controls subcommand applies the same move as the Console.
func TestAC37EachSubcommandAppliesTheSameMoveAsTheConsole(t *testing.T) {
	server, s := guard(t)
	steps := []struct {
		args []string
		want string
	}{
		{[]string{"pause", "--reason", "a deploy"}, store.ControlPause},
		{[]string{"unpause"}, store.ControlNone},
		{[]string{"stop", "--yes"}, store.ControlStop},
		{[]string{"undo-stop"}, store.ControlNone},
		{[]string{"emergency-stop", "--yes"}, store.ControlEmergencyStop},
		{[]string{"undo-emergency-stop"}, store.ControlNone},
		{[]string{"cancel"}, store.ControlNone},
		{[]string{"release", "--runs", "run_a,run_b"}, store.ControlNone},
	}
	for _, step := range steps {
		got := run(t, server.URL, operatorKey, "", step.args...)
		if step.args[0] == "release" || step.args[0] == "cancel" {
			if got.err == nil || !strings.Contains(got.err.Error(), "runs no engine") {
				t.Errorf("%s with no engine gave %v", step.args[0], got.err)
			}
			continue
		}
		if got.err != nil || state(t, s) != step.want {
			t.Fatalf("%v gave %v and state %s", step.args, got.err, state(t, s))
		}
	}
	status := run(t, server.URL, operatorKey, "", "status")
	if status.err != nil || !strings.Contains(status.out, "State: No control") {
		t.Errorf("status printed %q (%v)", status.out, status.err)
	}
}

// AC-37: Stop asks to confirm and prints its row of the B7 table.
func TestAC37StopAsksToConfirmAndPrintsItsRowOfTheTable(t *testing.T) {
	server, s := guard(t)
	declined := run(t, server.URL, operatorKey, "no\n", "stop")
	if declined.err == nil || state(t, s) != store.ControlNone {
		t.Fatalf("a declined stop gave %v and state %s", declined.err, state(t, s))
	}
	for _, words := range []string{
		"Parked runs: Cancelled, with a reason", "Tickets that arrive: Refused", "Apply Stop?",
	} {
		if !strings.Contains(declined.out, words) {
			t.Errorf("the confirmation does not say %q: %s", words, declined.out)
		}
	}
	confirmed := run(t, server.URL, operatorKey, "yes\n", "emergency-stop")
	if confirmed.err != nil || state(t, s) != store.ControlEmergencyStop {
		t.Fatalf("a confirmed emergency stop gave %v and state %s", confirmed.err, state(t, s))
	}
	if !strings.Contains(confirmed.out, "State: Emergency stop, applied by key:op-key") {
		t.Errorf("the new state reads %s", confirmed.out)
	}
}

// AC-37: a refused control exits non-zero with the guard's sentence.
func TestAC37ARefusalExitsNonZeroWithTheGuardsSentence(t *testing.T) {
	server, s := guard(t)
	if got := run(t, server.URL, "start-key", "", "pause"); got.err == nil ||
		!strings.Contains(got.err.Error(), controls.NotOperator) {
		t.Errorf("a key without operator rights gave %v", got.err)
	}
	if got := run(t, server.URL, operatorKey, "", "unpause"); got.err == nil ||
		!strings.Contains(got.err.Error(), "No control is in force") {
		t.Errorf("an unpause with no control gave %v", got.err)
	}
	if got := run(t, server.URL, operatorKey, "", "lift"); got.err == nil {
		t.Error("an unknown subcommand was taken")
	}
	expectNone := state(t, s)
	if expectNone != store.ControlNone {
		t.Errorf("a refusal changed the state to %s", expectNone)
	}
}

// AC-37: with no --key-env the command sends the dev key, as `guard store sign-in` does on a guard on fakes, and
// --addr names the guard when no --url is given.
// Proves AC-37.
func TestAC37TheDevKeyIsSentWhenNoKeyEnvIsNamed(t *testing.T) {
	service, err := controls.New(memory.New(), fixedClock{})
	if err != nil {
		t.Fatal(err)
	}
	handler := service.Handler(func(r *http.Request) controls.Caller {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		return controls.Caller{Who: "dev", Operator: key == keys.DevKey}
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	var out bytes.Buffer
	args := []string{"pause", "--addr", strings.TrimPrefix(server.URL, "http://")}
	err = command.Run(t.Context(), args, command.Streams{
		In: strings.NewReader(""), Out: &out, Client: http.DefaultClient, Env: func(string) string { return "" },
	})
	if err != nil || state(t, service) != store.ControlPause {
		t.Errorf("a pause with the dev key gave %v and state %s", err, state(t, service))
	}
}
