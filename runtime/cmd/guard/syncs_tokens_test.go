package main

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// @obligation AC-1203
func TestAC1203ExtraOfGivesTheConfirmPageTheViewFoldersTokenStylesheet(t *testing.T) {
	view := t.TempDir()
	sheet := ":root { --color-sindoor: #c0392b; }\n"
	if err := os.WriteFile(filepath.Join(view, "tokens.css"), []byte(sheet), 0o600); err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, mailconfirm.KeySize))
	env := func(name string) string {
		if name == framewire.MailLinkKey {
			return key
		}
		return ""
	}
	s := serving{options: serveOptions{View: view}, logger: slog.New(slog.DiscardHandler), env: env}
	held, hub := memory.New(), events.NewHub()
	wired, err := extraOf(context.Background(), s, held, hub, nil, signedIn{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	api := server.New(server.Options{Store: held, Hub: hub})
	wired.Mount(api)
	web := httptest.NewServer(api.Handler())
	t.Cleanup(web.Close)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, web.URL+mailconfirm.TokensPath, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || string(body) != sheet {
		t.Fatalf("GET %s gave %d %q, want 200 with the view folder's tokens.css", mailconfirm.TokensPath,
			response.StatusCode, body)
	}
}
