package server_test

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
)

// routedRefund is the shared routes fixture of the server tests: refund on http and mcp in the support group.
const routedRefund = `{"entries":1,"routes":[` +
	`{"kind":"http","address":"/support/refunds","agent":"refund","file":"entries/agents.ts","group":"support",` +
	`"auth":{"kind":"api-key","scope":"support"},"public":false,"rateLimit":{"count":60,"per":"min"}},` +
	`{"kind":"mcp","address":"/mcp","agent":"refund","file":"entries/agents.ts","group":"support",` +
	`"auth":{"kind":"api-key","scope":"support"},"public":false}]}`

// testKeys are the shared keys of the server tests, made at test time so no committed file holds one.
type testKeys struct {
	desk, refundOnly, other string
}

func freshKey() string {
	buffer := make([]byte, 32)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

func keysFile(t *testing.T, folder string) (string, testKeys) {
	t.Helper()
	made := testKeys{desk: freshKey(), refundOnly: freshKey(), other: freshKey()}
	line := func(name, value, permission string) string {
		return `{"name":"` + name + `","hash":"` + keys.Hash(value) + `","permissions":["` + permission + `"]}`
	}
	text := `{"keys":[` + line("desk", made.desk, "support:*") + "," + line("refund-only", made.refundOnly, "refund:run") +
		"," + line("other", made.other, "order-status:run") + `]}`
	path := filepath.Join(folder, "keys.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, made
}

// routedSite is a site routing from a copy of the contract's example entries, which a test may break.
func routedSite(t *testing.T) (*site, *entries.Source, string) {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "entries.json"), []byte(routedRefund), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "entries.json")
	source := entries.NewSource(path)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	keyPath, made := keysFile(t, folder)
	s := newSiteWith(t, func(options *server.Options) {
		options.Entries = source
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
	})
	s.keys = made
	return s, source, path
}

func TestAC26AnInvalidEntriesFileRefusesTheReloadAndKeepsThePreviousRoutes(t *testing.T) {
	s, source, path := routedSite(t)
	if err := os.WriteFile(path, []byte(`{"entries":1,"routes":[{"kind":"webhook"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusUnprocessableEntity)
	if _, ok := source.Table().HTTP("/support/refunds"); !ok {
		t.Error("a refused reload dropped the previous routes")
	}
	if err := os.WriteFile(path, []byte(`{"entries":1,"routes":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	if len(source.Table().Routes) != 0 {
		t.Error("a good reload kept the old routes")
	}
}
