package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const signInConfig = `{"format":1,"issuers":{"shop":{"issuer":"SHOP_ISSUER","jwks":"SHOP_JWKS","audience":"SHOP_AUD",` +
	`"kinds":["user","client"],"entries":["support"]}},"console":{"issuer":"shop","clientId":"CONSOLE_ID",` +
	`"authorize":"AUTH_AT","token":"EXCHANGE_AT","environment":"CONSOLE_ENV","company":"CONSOLE_CO"}}`

func signInServing(t *testing.T, text string) (serving, *bytes.Buffer) {
	t.Helper()
	folder := t.TempDir()
	if text != "" {
		if err := os.WriteFile(filepath.Join(folder, signInFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	values := map[string]string{
		"SHOP_ISSUER": "https://login.shop.example", "SHOP_JWKS": "https://login.shop.example/keys",
		"SHOP_AUD": "app", "CONSOLE_ID": "console", "AUTH_AT": "https://login.shop.example/a",
		"EXCHANGE_AT": "https://login.shop.example/t", "CONSOLE_ENV": "prod", "CONSOLE_CO": "acme",
	}
	var logged bytes.Buffer
	return serving{
		options: serveOptions{Entries: filepath.Join(folder, "entries.json"), Addr: "localhost:4317"},
		logger:  slog.New(slog.NewTextHandler(&logged, nil)), env: func(key string) string { return values[key] },
	}, &logged
}

func TestAC22TheGuardTrustsTheListedIssuersWithOneFencedKeySetEach(t *testing.T) {
	s, _ := signInServing(t, signInConfig)
	trusted := callersOf(s, nil)
	if trusted.verifier == nil || trusted.console == nil || len(trusted.verifier.Issuers) != 1 ||
		trusted.verifier.Resource != consoleOf(s.options) || trusted.verifier.Keys("shop") == nil {
		t.Fatalf("got %+v", trusted)
	}
}

func TestAC22ASignInConfigThatIsMissingOrBrokenTrustsNoIssuer(t *testing.T) {
	s, _ := signInServing(t, "")
	if trusted := callersOf(s, nil); trusted.verifier != nil {
		t.Error("a guard with no sign-in config trusted an issuer")
	}
	s, logged := signInServing(t, "{")
	trusted := callersOf(s, nil)
	if trusted.verifier != nil || !strings.Contains(logged.String(), "no issuer is trusted") {
		t.Errorf("a broken config: %s", logged)
	}
	s, _ = signInServing(t, `{"format":1,"issuers":{}}`)
	if trusted := callersOf(s, nil); trusted.verifier != nil {
		t.Error("an empty config trusted an issuer")
	}
}

func TestAC22ASignInFenceReachesOnlyItsOneHost(t *testing.T) {
	fenced := fenceTo("sign-in-shop", "https://login.shop.example/keys")
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://evil.example/keys",
		http.NoBody)
	response, err := fenced.RoundTrip(request)
	if response != nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, connections.ErrFenced) {
		t.Errorf("the fence reached another host: %v", err)
	}
	if fenceTo("broken", "%zz") == nil {
		t.Error("an unreadable address gave no fence")
	}
}
