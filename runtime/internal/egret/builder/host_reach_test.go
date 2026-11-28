package builder

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// The existing builds run on a stand-in engine that has no gateway to probe; every test here that needs the check
// replaces it, and the rest see it pass.
var defaultProbe = probeHost //nolint:gochecknoglobals // the real check, kept for the test that runs it

func TestMain(m *testing.M) {
	probeHost = func(context.Context, *Builder, string) error { return nil }
	os.Exit(m.Run())
}

const (
	gatewayV4 = "172.30.0.1"
	gatewayV6 = "fd00::1"
)

// reaching builds the check over a fake dialer the way the builder does, for one gateway pair.
func reaching(dial Dialer) func(context.Context, *Builder, string) error {
	return func(ctx context.Context, _ *Builder, _ string) error {
		return refuseReachable(ctx, hostTargets([]string{gatewayV4, gatewayV6}), dial)
	}
}

// answersOn is a dialer where only the given targets complete a connection and the rest are refused.
func answersOn(targets ...string) Dialer {
	return func(_ context.Context, target string) error {
		if slices.Contains(targets, target) {
			return nil
		}
		return &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	}
}

// TestAC33AHostThatAnswersOnTheBuildNetworkRefusesTheBuildBeforeAnySourceGoesIn proves a completed connection on the
// IPv4 gateway, the IPv6 gateway or the host-gateway name, on each host port, refuses the build with
// builder-host-reachable and that no archive reached the builder container.
func TestAC33AHostThatAnswersOnTheBuildNetworkRefusesTheBuildBeforeAnySourceGoesIn(t *testing.T) {
	for _, host := range []string{gatewayV4, gatewayV6, hostGatewayName} {
		for _, port := range hostPorts {
			target := net.JoinHostPort(host, port)
			t.Run(target, func(t *testing.T) {
				defer func(was func(context.Context, *Builder, string) error) { probeHost = was }(probeHost)
				probeHost = reaching(answersOn(target))
				docker := newStandin(RuntimeGVisor)
				_, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a"))
				var failure *Failure
				if !codeIs(err, CodeHostReachable) || !errors.As(err, &failure) || failure.Host != target {
					t.Fatalf("an answer on %s got %v", target, err)
				}
				if len(docker.put) != 0 {
					t.Fatalf("source went in before the check refused: %v", docker.put)
				}
			})
		}
	}
}

// TestAC34RefusedOrSilentProbesLetTheBuildGoOnAndAProbeThatCannotFinishRefuses proves a connection refused or a
// timeout on every target lets the build run, and a probe that fails some other way, never answers before the run
// ends, or finds no gateway refuses it.
func TestAC34RefusedOrSilentProbesLetTheBuildGoOnAndAProbeThatCannotFinishRefuses(t *testing.T) {
	targets := hostTargets([]string{gatewayV4, gatewayV6})
	if len(targets) != 9 {
		t.Fatalf("targets = %v, want two gateways and the name on three ports", targets)
	}
	silent := func(_ context.Context, target string) error {
		if len(target)%2 == 0 {
			return os.ErrDeadlineExceeded
		}
		return syscall.ECONNREFUSED
	}
	if err := refuseReachable(t.Context(), targets, silent); err != nil {
		t.Fatalf("refused and silent targets got %v", err)
	}
	defer func(was func(context.Context, *Builder, string) error) { probeHost = was }(probeHost)
	probeHost = reaching(silent)
	if _, err := fixture(t, newStandin(RuntimeGVisor), "a").Build(t.Context(), release("a"), digestOf("a")); err != nil {
		t.Fatalf("a build over a silent host got %v", err)
	}
	broken := func(context.Context, string) error { return errors.New("the probe could not run") }
	if err := refuseReachable(t.Context(), targets, broken); !failedWith(err, CodeHostReachable) {
		t.Fatalf("a probe that could not run got %v", err)
	}
	hung := func(ctx context.Context, _ string) error { <-ctx.Done(); return ctx.Err() }
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if err := refuseReachable(gone, targets, hung); !failedWith(err, CodeHostReachable) {
		t.Fatalf("a probe cut short got %v", err)
	}
	docker := newStandin(RuntimeGVisor)
	probeHost = func(context.Context, *Builder, string) error {
		return failed(CodeHostReachable)
	}
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeHostReachable) {
		t.Fatalf("a probe that cannot run got %v", err)
	}
}

func failedWith(err error, code string) bool {
	var failure *Failure
	return errors.As(err, &failure) && failure.Code == code
}

// TestAC34TheSandboxProbeReadsWhatTheContainerFoundAndFailsClosedOnAGap proves the default dialer answers from the
// probe container's output, and a container that exits badly or leaves a target unreported is an error.
func TestAC34TheSandboxProbeReadsWhatTheContainerFoundAndFailsClosedOnAGap(t *testing.T) {
	targets := []string{"172.30.0.1:8444", "172.30.0.1:2375"}
	run := func(logs string, exit int64) (Dialer, error) {
		docker := newStandin(RuntimeGVisor)
		docker.behave = func(string, []string) outcome { return outcome{logs: logs, exit: exit} }
		return fixture(t, docker, "a").sandboxDialer(t.Context(), "net", targets)
	}
	dial, err := run("172.30.0.1:8444 refused\n172.30.0.1:2375 answered\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := dial(t.Context(), targets[0]); !notAnswering(err) {
		t.Fatalf("a refused target got %v", err)
	}
	if err := dial(t.Context(), targets[1]); err != nil {
		t.Fatalf("an answering target got %v", err)
	}
	for _, bad := range []struct {
		logs string
		exit int64
	}{{"172.30.0.1:8444 refused\n", 0}, {"172.30.0.1:8444 refused\n172.30.0.1:2375 refused\n", 1}} {
		if _, err := run(bad.logs, bad.exit); err == nil {
			t.Fatalf("a probe with logs %q and exit %d was trusted", bad.logs, bad.exit)
		}
	}
	dial, err = run("172.30.0.1:8444 error\n172.30.0.1:2375 timeout\n", 0)
	if err != nil || notAnswering(dial(t.Context(), targets[0])) || !notAnswering(dial(t.Context(), targets[1])) {
		t.Fatalf("an error must fail closed and a timeout must not answer: %v", err)
	}
}

// gatewayEngine answers the network read with a canned address plan and sends every other call to the stand-in.
type gatewayEngine struct {
	docker *standin
	plan   string
	status int
}

func (g gatewayEngine) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/networks/") {
		body := strings.NewReader(g.plan)
		return &http.Response{StatusCode: g.status, Body: io.NopCloser(body), Header: http.Header{}}, nil
	}
	return g.docker.RoundTrip(r)
}

// TestAC34TheBuildersOwnCheckProbesEveryGatewayFromTheSandbox proves the check as the builder runs it: it reads the
// gateways, probes the three ports of each and of the host-gateway name from one sandbox, and refuses on an answer, on
// an unreadable or empty network and on an output with a gap.
func TestAC34TheBuildersOwnCheckProbesEveryGatewayFromTheSandbox(t *testing.T) {
	plan := `{"IPAM":{"Config":[{"Gateway":"` + gatewayV4 + `"},{"Gateway":"` + gatewayV6 + `"}]}}`
	targets := hostTargets([]string{gatewayV4, gatewayV6})
	check := func(plan string, status int, answers func(string) string) error {
		docker := newStandin(RuntimeGVisor)
		docker.behave = func(string, []string) outcome {
			var logs strings.Builder
			for _, target := range targets {
				logs.WriteString(target + " " + answers(target) + "\n")
			}
			return outcome{logs: logs.String()}
		}
		b := fixture(t, docker, "a")
		b.docker = engine.Over(gatewayEngine{docker: docker, plan: plan, status: status})
		return defaultProbe(t.Context(), b, "net")
	}
	refused := func(string) string { return "refused" }
	if err := check(plan, http.StatusOK, refused); err != nil {
		t.Fatalf("a silent host got %v", err)
	}
	answering := func(target string) string {
		if target == net.JoinHostPort(hostGatewayName, "2376") {
			return "answered"
		}
		return "refused"
	}
	for name, got := range map[string]error{
		"an answering host":    check(plan, http.StatusOK, answering),
		"an empty plan":        check(`{"IPAM":{"Config":[]}}`, http.StatusOK, refused),
		"an unreadable plan":   check(plan, http.StatusInternalServerError, refused),
		"an unreadable report": check(plan, http.StatusOK, func(string) string { return "" }),
	} {
		if !failedWith(got, CodeHostReachable) {
			t.Fatalf("%s got %v", name, got)
		}
	}
}
