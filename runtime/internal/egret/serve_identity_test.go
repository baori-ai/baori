package egret

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const (
	originKey   = "BAORI_CONNECTOR_ORIGIN"
	nameKey     = "BAORI_SERVER_NAME"
	frontName   = "front"
	plainOrigin = "https://srv.example"
	portOrigin  = "https://srv.example:8443"
)

// identityBuild enrols one machine install command with the settings given on top of its own, and gives the enrol
// request Egret received and what the server printed.
func identityBuild(t *testing.T, extra map[string]string) (EnrolRequest, string, error) {
	t.Helper()
	m := newMachineEnrolment(t)
	for name, value := range extra {
		m.env[name] = value
	}
	cfg, err := readConfig(envOf(m.env))
	if err != nil {
		t.Fatalf("reading the config: %v", err)
	}
	notes := &bytes.Buffer{}
	cfg.notes = notes
	cfg.parts = Parts{Enrol: func(_ context.Context, _ *http.Client, request EnrolRequest) error {
		m.requests = append(m.requests, request)
		return nil
	}}
	_, err = buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)})
	if len(m.requests) != 1 {
		t.Fatalf("the enrol request was sent %d times", len(m.requests))
	}
	return m.requests[0], notes.String(), err
}

// @obligation AC-20
// TestAC20EnrolCarriesTheOriginAndTheNameAndTheNameFallsBackToTheHost proves the enrol request carries both set
// values, the host with its port when only the origin is set, also for a trailing slash, and always validates.
func TestAC20EnrolCarriesTheOriginAndTheNameAndTheNameFallsBackToTheHost(t *testing.T) {
	cases := []struct {
		name         string
		env          map[string]string
		origin, host string
	}{
		{
			"both",
			map[string]string{originKey: plainOrigin, nameKey: frontName},
			plainOrigin, frontName,
		},
		{
			"origin only",
			map[string]string{originKey: plainOrigin},
			plainOrigin, "srv.example",
		},
		{
			"port",
			map[string]string{originKey: portOrigin},
			portOrigin, "srv.example:8443",
		},
		{
			"trailing slash",
			map[string]string{originKey: portOrigin + "/"},
			portOrigin, "srv.example:8443",
		},
	}
	for _, c := range cases {
		request, notes, err := identityBuild(t, c.env)
		if err != nil || request.ServerOrigin != c.origin || request.ServerName != c.host {
			t.Errorf("%s: got %+v, %v", c.name, request, err)
		}
		if request.Valid() != nil || notes != "" {
			t.Errorf("%s: the request is not valid (%v) or the server printed %q", c.name, request.Valid(), notes)
		}
	}
}

// @obligation AC-26
// TestAC26NoOriginEnrolsWithoutIdentityAndPrintsHowToSetIt proves a server with no origin enrols without the identity
// fields and prints how to set BAORI_CONNECTOR_ORIGIN.
func TestAC26NoOriginEnrolsWithoutIdentityAndPrintsHowToSetIt(t *testing.T) {
	request, notes, err := identityBuild(t, map[string]string{nameKey: "orphan"})
	if err != nil || request.ServerOrigin != "" || request.ServerName != "" || request.Valid() != nil {
		t.Fatalf("no origin gave %+v, %v", request, err)
	}
	if !strings.Contains(notes, originKey) || !strings.Contains(notes, "https://") {
		t.Fatalf("the server did not say how to set its origin: %q", notes)
	}
}

// @obligation AC-26
// TestAC26AHostileOriginIsNeverSentInTheEnrolRequest proves an origin with a path, query, userinfo or fragment, or one
// that is not https, enrols without the identity fields and says how to set a plain origin.
func TestAC26AHostileOriginIsNeverSentInTheEnrolRequest(t *testing.T) {
	for _, hostile := range []string{
		"https://srv.example/path", "https://srv.example?x=1", "https://user:pass@srv.example",
		"http://srv.example", "ftp://srv.example", "https://srv.example#frag", "https://srv.example//",
	} {
		request, notes, err := identityBuild(t, map[string]string{
			originKey: hostile, nameKey: frontName,
		})
		if err != nil || request.ServerOrigin != "" || request.ServerName != "" || request.Valid() != nil {
			t.Errorf("%q was sent: %+v, %v", hostile, request, err)
		}
		if !strings.Contains(notes, originKey) {
			t.Errorf("%q printed %q", hostile, notes)
		}
	}
}

// @obligation AC-21
// TestAC21AChangedOriginOrNameShowsOnTheNextSync proves observed state reads the settings on every sync, so a new
// origin or name shows on the next one, and a removed origin takes the name with it.
func TestAC21AChangedOriginOrNameShowsOnTheNextSync(t *testing.T) {
	down := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer down.Close()
	client, err := NewClient(down.URL, requestKey(t), fixedClock{now: time.Unix(1000, 0)}, down.Client(), nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	clock := fixedClock{now: time.Unix(1000, 0)}
	conn := NewConnector(client, &MemoryStore{}, clock, wakes.Inside{}, noSpread())
	settings := map[string]string{originKey: "https://one.example"}
	var seen []ObservedState
	cfg := serveConfig{environment: envProduction, env: envOf(settings), parts: Parts{
		Observe: func(_ context.Context, base ObservedState, _ time.Time) ObservedState {
			seen = append(seen, base)
			return base
		},
	}}
	syncOnce(context.Background(), conn, cfg, clock)
	settings[originKey] = "https://two.example:8443"
	settings[nameKey] = "second"
	syncOnce(context.Background(), conn, cfg, clock)
	delete(settings, originKey)
	syncOnce(context.Background(), conn, cfg, clock)
	want := [][2]string{{"https://one.example", "one.example"}, {"https://two.example:8443", "second"}, {"", ""}}
	if len(seen) != len(want) {
		t.Fatalf("observed %d times", len(seen))
	}
	for i, got := range seen {
		if got.ServerOrigin != want[i][0] || got.ServerName != want[i][1] || got.Valid() != nil {
			t.Errorf("sync %d carried %q %q (valid %v), want %v", i, got.ServerOrigin, got.ServerName, got.Valid(), want[i])
		}
	}
}
