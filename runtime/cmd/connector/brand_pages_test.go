package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
)

// TestAC9TheWiredConnectorServesTheTokensAndTheFonts proves the connector, as it is wired, serves the tokens
// stylesheet and both fonts with their types and the bytes of their sources, and that the pages that load them keep the
// Content-Security-Policy they had: this server's own files and the one script named by its hash.
func TestAC9TheWiredConnectorServesTheTokensAndTheFonts(t *testing.T) {
	r := newRoadRig(t)
	for path, want := range map[string]struct{ kind, source string }{
		pages.TokensPath:                           {"text/css; charset=utf-8", "tokens/src/tokens.css"},
		pages.FontsPrefix + "jakarta-body.ttf":     {"font/ttf", "view/public/fonts/jakarta-body.ttf"},
		pages.FontsPrefix + "jakarta-semibold.ttf": {"font/ttf", "view/public/fonts/jakarta-semibold.ttf"},
	} {
		source, err := os.ReadFile(filepath.Join("..", "..", "..", "packages", want.source))
		if err != nil || len(source) == 0 {
			t.Fatalf("reading %s: %v", want.source, err)
		}
		got := r.call(t, http.MethodGet, path, "", nil)
		if got.status != http.StatusOK || got.header.Get("Content-Type") != want.kind || got.body != string(source) {
			t.Errorf("GET %s answered %d %q with %d bytes, want %q with the %d bytes of %s", path, got.status,
				got.header.Get("Content-Type"), len(got.body), want.kind, len(source), want.source)
		}
	}
	hash, _ := pages.ScriptHash(passkey.ScriptName)
	policy := "default-src 'self'; script-src 'self' '" + hash + "'; frame-ancestors 'none'; base-uri 'none'; " +
		"form-action 'self'"
	page := r.call(t, http.MethodGet, "/_baori/v1/passkeys/new", "", nil)
	if got := page.header.Get("Content-Security-Policy"); got != policy {
		t.Fatalf("got the policy %q, want %q", got, policy)
	}
}
