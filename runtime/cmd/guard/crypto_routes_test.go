package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// @obligation AC-50
// The crypto routes are mounted only once the guard's cryptography started, and a caller without full access is
// refused in one sentence before the report or the key export is reached.
func TestAC50TheCryptoRoutesRefuseACallerWithoutFullAccess(t *testing.T) {
	s := serving{logger: slog.New(slog.DiscardHandler), env: envWith("")}
	api := server.New(server.Options{Store: memory.New(), Hub: events.NewHub(), Logger: s.logger})
	mountCrypto(s, api) // no cryptography: nothing mounted
	if _, err := startCrypto(t.Context(), &s); err != nil {
		t.Fatal(err)
	}
	s.kept = &kept{}
	mountCrypto(s, api)
	reached := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
	for _, call := range []struct{ method, path string }{
		{http.MethodGet, "/api/crypto"}, {http.MethodPost, "/api/crypto/export-keys"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), call.method, call.path, strings.NewReader("{}"))
		rec := httptest.NewRecorder()
		adminOnly(api, next).ServeHTTP(rec, r)
		if rec.Code != http.StatusForbidden || reached || !strings.Contains(rec.Body.String(), "operator key") {
			t.Fatalf("%s %s without full access gave %d %s", call.method, call.path, rec.Code, rec.Body.String())
		}
	}
}

// A guard whose environment memory keys the key store refuses stops before it serves or seals, in one sentence.
func TestTheGuardStopsWhenItsCryptographyRefusesToStart(t *testing.T) {
	root := strings.Repeat("09", 32)
	env := func(name string) string {
		if name == memoryrules.PreviousKeyEnv {
			return "not a key"
		}
		if name == memoryrules.KeyEnv {
			return root
		}
		return ""
	}
	s := serving{options: serveOptions{mode: engine.ModeLive}, logger: slog.New(slog.DiscardHandler), env: env}
	if _, _, _, _, err := startServing(t.Context(), &s); err == nil {
		t.Fatal("a refused key store started serving")
	}
	if _, err := rotatingUnder(s, &memorystep.Store{}, nil); err == nil {
		t.Fatal("a refused key store sealed")
	}
}

// A GODEBUG setting that turns off the suite's key exchange refuses start-up before the guard listens.
func TestTheGuardRefusesToServeWithTheSuitesKeyExchangeTurnedOff(t *testing.T) {
	t.Setenv("GODEBUG", "tlsmlkem=0")
	if err := runServe(t.Context(), []string{"--addr=127.0.0.1:0"}); err == nil ||
		!strings.Contains(err.Error(), "tlsmlkem") {
		t.Fatalf("serving with tlsmlkem=0 gave %v", err)
	}
}
