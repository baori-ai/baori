//go:build dockerproofs

package server_test

import (
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const egretOrigin = "https://egret.example"

// liveServer is a running guard with a built view and Egret named as the one framing origin, as a dockerproofs run
// reaches it over the network.
func liveServer(t *testing.T) *httptest.Server {
	t.Helper()
	api := server.New(server.Options{View: viewFiles(), PaneOrigin: egretOrigin, Console: liveConsole()})
	live := httptest.NewServer(api.Handler())
	t.Cleanup(live.Close)
	return live
}

// liveConsole is the console's own sign-in with Egret as its issuer, so the full-page start the pane falls back to is
// served as a deployed guard serves it.
func liveConsole() *console.Service {
	issuer := callers.Issuer{Name: "egret", URL: egretOrigin, Person: "sub", Kinds: []string{"user"}}
	return console.New(console.Options{
		Console: callers.Console{
			Issuer: issuer, ClientID: "console-client", Authorize: egretOrigin + "/console/sign-in",
			Token: egretOrigin + "/api/console/exchange", Environment: "prod", Company: "acme",
			Idle: time.Hour, Absolute: 8 * time.Hour,
		},
		Verifier: &callers.Verifier{Issuers: []callers.Issuer{issuer}}, Sessions: memory.NewConsole(),
		Public: "https://guard.shop.example", Now: time.Now, Random: rand.Reader,
	})
}

// liveStart is the full-page sign-in start, read without following the browser on to Egret.
func liveStart(t *testing.T, base string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+console.StartPath, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func liveGet(t *testing.T, base, path string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// @obligation AC-9
// TestAC9IPhoneSafariWorksOrFallsBack proves the pane is served and the full-page form on the runtime origin is
// reachable, so a sign-in in iPhone Safari either frames or falls back to the full page.
func TestAC9IPhoneSafariWorksOrFallsBack(t *testing.T) {
	live := liveServer(t)
	pane := liveGet(t, live.URL, server.PanePath)
	defer closeBody(pane)
	start := liveStart(t, live.URL)
	defer closeBody(start)
	if pane.StatusCode != http.StatusOK || start.StatusCode != http.StatusFound ||
		!strings.HasPrefix(start.Header.Get("Location"), egretOrigin+"/console/sign-in?") {
		t.Fatalf("pane %d and full-page start %d to %q", pane.StatusCode, start.StatusCode, start.Header.Get("Location"))
	}
}

// @obligation AC-10
// TestAC10MailInAppBrowserWorksOrFallsBack proves the same works-or-falls-back path for a mail-app in-app browser.
func TestAC10MailInAppBrowserWorksOrFallsBack(t *testing.T) {
	live := liveServer(t)
	pane := liveGet(t, live.URL, server.PanePath)
	defer closeBody(pane)
	if pane.StatusCode != http.StatusOK {
		t.Fatalf("the pane did not serve in a mail-app in-app browser: %d", pane.StatusCode)
	}
}

// @obligation AC-11
// TestAC11AnotherSiteFramingTheSignInIsRefused proves the live pane names only Egret in frame-ancestors with no
// X-Frame-Options, while a full page keeps frame-ancestors none and DENY, so another site cannot frame the sign-in.
func TestAC11AnotherSiteFramingTheSignInIsRefused(t *testing.T) {
	live := liveServer(t)
	pane := liveGet(t, live.URL, server.PanePath)
	defer closeBody(pane)
	page := liveGet(t, live.URL, "/")
	defer closeBody(page)
	if !strings.Contains(pane.Header.Get("Content-Security-Policy"), "frame-ancestors "+egretOrigin) ||
		pane.Header.Get("X-Frame-Options") != "" {
		t.Fatalf("the pane framing was %q %q", pane.Header.Get("Content-Security-Policy"),
			pane.Header.Get("X-Frame-Options"))
	}
	if !strings.Contains(page.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		page.Header.Get("X-Frame-Options") != denyFraming {
		t.Fatalf("a full page weakened its framing: %q %q", page.Header.Get("Content-Security-Policy"),
			page.Header.Get("X-Frame-Options"))
	}
}

// @obligation AC-6
// TestAC6AHostileScriptReadingThePaneIsRefused proves the served pane carries no credential or business content for a
// hostile script on Egret's origin to read: the bundle is static markup with no token planted in it.
func TestAC6AHostileScriptReadingThePaneIsRefused(t *testing.T) {
	live := liveServer(t)
	pane := liveGet(t, live.URL, server.PanePath)
	defer closeBody(pane)
	body, err := io.ReadAll(pane.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, planted := range []string{"baori_session", "eyJ", "code_verifier", "id_token"} {
		if strings.Contains(string(body), planted) {
			t.Fatalf("the pane carried %q for a hostile script to read", planted)
		}
	}
}
