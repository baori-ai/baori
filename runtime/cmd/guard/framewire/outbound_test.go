package framewire

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

// @obligation AC-99
// TestOneListServesBothDirections proves the guard reads the calls between agents once: the outbound seam and the
// inbound route share one list, a guard with none set gives a seam that refuses every agent tool, and the extra
// certificates for a callee's front door are read from BAORI_PEERS_ROOTS.
func TestOneListServesBothDirections(t *testing.T) {
	dir := t.TempDir()
	base := peersSettings(t, dir, newTestKey(t), newTestKey(t))
	held, err := NewPeers(inputs(t, base))
	if err != nil || held == nil {
		t.Fatalf("the peers settings gave %v %v", held, err)
	}
	in := inputs(t, settings{})
	in.Peers = held
	w, err := Build(in)
	if err != nil || !slices.Contains(w.Patterns(), peers.Pattern) {
		t.Fatalf("a held list mounted %v %v", w.Patterns(), err)
	}
	assertSeam(t, held)
}

func assertSeam(t *testing.T, held *Peers) {
	t.Helper()
	table := &connections.Table{Connections: map[string]connections.Connection{"desk": {Driver: "agent"}}}
	seam := held.Seam(table)
	if seam.List != held.list || seam.Environment != calleeEnv || seam.Key == nil || seam.Network == nil {
		t.Fatalf("the seam holds %+v", seam)
	}
	server := connections.ServerOf(mustURL(t, "https://desk.example"), false)
	if seam.Network("desk", server) == nil {
		t.Fatal("the seam has no network")
	}
	none, err := NewPeers(inputs(t, settings{}))
	if none != nil || err != nil || (*Peers)(nil).Seam(table).Expresses(connections.Tool{Connection: "desk"}) == nil {
		t.Fatalf("no settings gave %v %v", none, err)
	}
}

// TestPeersRoots proves BAORI_PEERS_ROOTS: a missing file and a file with no certificate stop the guard, and a PEM
// certificate is trusted beside the system's.
func TestPeersRoots(t *testing.T) {
	dir := t.TempDir()
	base := peersSettings(t, dir, newTestKey(t), newTestKey(t))
	with := func(path string) error {
		s := settings{PeersRoots: path}
		for k, v := range base {
			s[k] = v
		}
		_, err := NewPeers(inputs(t, s))
		return err
	}
	empty := filepath.Join(dir, "empty.pem")
	writeTestFile(t, empty, []byte("no certificate"))
	if with(filepath.Join(dir, "missing.pem")) == nil || with(empty) == nil {
		t.Fatal("a missing or empty roots file was taken")
	}
	front := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(front.Close)
	good := filepath.Join(dir, "roots.pem")
	writeTestFile(t, good, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: front.Certificate().Raw}))
	if err := with(good); err != nil {
		t.Fatalf("a PEM certificate was refused: %v", err)
	}
	if with("") != nil {
		t.Fatal("no roots file stopped the guard")
	}
	base[PeersSigner] = "no signing key here"
	if with("") == nil {
		t.Fatal("a broken signer was taken")
	}
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
