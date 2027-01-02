package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	opsEnv   = "TEST_OPERATOR_KEY"
	opsKey   = "an-operator-key"
	keyEnv   = "--key-env"
	urlFlag  = "--url"
	connFlag = "--connection"
	addrFlag = "--addr"

	// nobodyAt is an address of this machine where nothing listens.
	nobodyAt = "127.0.0.1:1"

	// notReadable is what is said of an address no request can be made to.
	notReadable = "cannot be read"
)

// heldGuard stands in for a running guard: it holds the project's store and serves the owner's sign-in routes over
// it, giving full access to the operator key only.
func heldGuard(t *testing.T, p *signInProject) *httptest.Server {
	t.Helper()
	opened, err := embedded.Open(context.Background(), p.args[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	table, err := connections.Load(p.args[5])
	if err != nil {
		t.Fatal(err)
	}
	s := serving{options: serveOptions{Console: guardConsole}, env: func(key string) string { return p.env[key] }}
	service, err := signInService(s, table, opened)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(service.Owner(func(r *http.Request) (string, bool) {
		return "key:ops", r.Header.Get("Authorization") == "Bearer "+opsKey
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAC7AC50TheOwnersCommandsReachTheRunningGuardThatHoldsTheStore(t *testing.T) {
	p := newSignInProject(t, false)
	p.env[opsEnv] = opsKey
	guard := heldGuard(t, p)
	remote := []string{urlFlag, guard.URL + "/", keyEnv, opsEnv}
	link := p.must("link", append([]string{connFlag, calendarName, "--actor", annActor}, remote...)...)
	if !strings.HasPrefix(link["address"].(string), guardConsole+signin.StartPath+"?link=") {
		t.Fatalf("a link through the running guard, got %v", link)
	}
	state := p.must("state", append([]string{connFlag, calendarName, "--actor", annActor}, remote...)...)
	if state["state"] != signin.StateNeeds {
		t.Fatalf("got %v", state)
	}
	byAddr := []string{addrFlag, strings.TrimPrefix(guard.URL, "http://"), keyEnv, opsEnv}
	if gone := p.must("withdraw", append([]string{connFlag, calendarName}, byAddr...)...); gone["withdrawn"] != 0.0 {
		t.Fatalf("a withdrawal through the guard's own address, got %v", gone)
	}
	refusals := map[string][]string{
		signin.OwnerRefused:      {verbCounts, urlFlag, guard.URL},
		"this run has no person": {"link", connFlag, calendarName, urlFlag, guard.URL, keyEnv, opsEnv},
		"stop it, then keep":     {"keep", connFlag, driveName, urlFlag, guard.URL},
		"does not answer":        {verbCounts, urlFlag, "http://127.0.0.1:1"},
		"guard store sign-in":    {verbCounts, urlFlag, "http://bad host"},
	}
	for says, args := range refusals {
		if _, err := p.run(args[0], args[1:]...); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%v gave %v, want %q", args, err, says)
		}
	}
}

func TestAnAnswerWithNoSentenceNamesTheGuardsStatus(t *testing.T) {
	p := newSignInProject(t, false)
	heldGuard(t, p)
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(silent.Close)
	if _, err := p.run(verbCounts, urlFlag, silent.URL); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("got %v", err)
	}
}

// TestAC57AC61AGuardThatIsNotThereIsNamedWithTheNextStep proves doctor's advice names its own flag, and that an
// address a person gave is theirs to check, without the same advice again.
func TestAC57AC61AGuardThatIsNotThereIsNamedWithTheNextStep(t *testing.T) {
	p := newSignInProject(t, false)
	heldGuard(t, p)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"doctor, no address", []string{verbStates, addrFlag, nobodyAt}, "guard store sign-in states: the running guard " +
			"does not answer at http://127.0.0.1:1; run baori doctor --url http://127.0.0.1:<port> " +
			"with the address baori dev printed"},
		{"doctor, an address given", []string{verbStates, urlFlag, "http://127.0.0.1:1/"}, "guard store sign-in states: " +
			"the running guard does not answer at http://127.0.0.1:1; check the address"},
		{"another verb, no address", []string{verbCounts, addrFlag, nobodyAt}, "guard store sign-in counts: " +
			"a running guard holds the store and does not answer at http://127.0.0.1:1; give its address with --url"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := p.run(c.args[0], c.args[1:]...); err == nil || err.Error() != c.want {
				t.Fatalf("got %v, want %s", err, c.want)
			}
		})
	}
}

// TestAC61ARefusedKeySaysHowToGiveOne proves doctor's verb turns a guard's refusal into the flag to use.
func TestAC61ARefusedKeySaysHowToGiveOne(t *testing.T) {
	p := newSignInProject(t, false)
	p.env[opsEnv] = "fake-wrong-key"
	guard := heldGuard(t, p)
	for says, args := range map[string][]string{
		"the guard at " + guard.URL + " needs a key; give an operator key with --key": {urlFlag, guard.URL},
		"the guard at " + guard.URL + " refused the key; give an operator key of that guard with --key": {
			urlFlag, guard.URL, keyEnv, opsEnv,
		},
	} {
		if _, err := p.run(verbStates, args...); err == nil || !strings.HasSuffix(err.Error(), says) {
			t.Errorf("got %v, want %q", err, says)
		}
	}
}

// TestAC60NoErrorHoldsTheKeyOrTheUserAndPasswordOfTheAddress proves it for a guard that is not there, an address that
// cannot be read and a guard that repeats the key.
func TestAC60NoErrorHoldsTheKeyOrTheUserAndPasswordOfTheAddress(t *testing.T) {
	const planted, user, password = "fake-planted-key", "planted-user", "planted-password"
	p := newSignInProject(t, false)
	p.env[opsEnv] = planted
	heldGuard(t, p)
	telling := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"the key fake-planted-key is not known"}`))
	}))
	t.Cleanup(telling.Close)
	with := "http://" + user + ":" + password + "@"
	for address, want := range map[string]string{
		with + nobodyAt:      "http://127.0.0.1:1; check the address",
		with + "bad host":    notReadable,
		with + "127.0.0.1:x": notReadable,
		with:                 notReadable,
		with + strings.TrimPrefix(telling.URL, "http://"): "the key (the key) is not known",
	} {
		_, err := p.run(verbStates, urlFlag, address, keyEnv, opsEnv)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s gave %v, want %q", address, err, want)
		}
		for _, secret := range []string{planted, user, password} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%q is in %v", secret, err)
			}
		}
	}
}
