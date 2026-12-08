package cryptowire

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
)

func TestTheReportIsServedReadOnlyWithTheKeyStoreAndStricterSetting(t *testing.T) {
	plans := t.TempDir()
	writePlan(t, plans, "a.json", `{"crypto":{"requestLocks":2}}`)
	w := started(t, Config{Env: envOf(map[string]string{memory.KeyEnv: hexKey(1)}), StateDir: t.TempDir(), Plans: plans})
	d := fake.New()
	rec := httptest.NewRecorder()
	w.ReportHandler(d).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/crypto", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("report status %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		Suite    string `json:"suite"`
		KeyStore struct {
			Backend    string `json:"backend"`
			Persistent bool   `json:"persistent"`
		} `json:"keyStore"`
		Strict struct {
			RequestLocks int `json:"requestLocks"`
		} `json:"strict"`
		Keys []struct {
			KeyID string `json:"keyId"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Suite == "" || got.KeyStore.Backend != backendFolder || got.Strict.RequestLocks != 2 || len(got.Keys) != 1 {
		t.Fatalf("report %+v", got)
	}
	if strings.Contains(rec.Body.String(), hexKey(1)) {
		t.Fatal("the report holds key material")
	}
	in := w.Inputs(context.Background(), broken{d})
	if in.Relock.KeyID != "" {
		t.Fatal("an unreadable progress record gave a relock key")
	}
}

// presenceKey is a person's strict presence key in a trust policy, and a signer for statements under it.
func presenceKey(t *testing.T) (contract.TrustPolicy, dsse.Signer) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	id := chain.DigestOf(der)
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	policy := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{{
		Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(id), PublicKey: base64.StdEncoding.EncodeToString(der),
		Scope: []string{chain.ScopeStrict}, Presence: true, Person: "ada",
	}}}
	return policy, signer
}

func signedStatement(t *testing.T, signer dsse.Signer, name string, at time.Time) []byte {
	t.Helper()
	payload, _ := json.Marshal(statement{Action: exportAction, Name: name, At: at})
	envelope, err := signer.Sign(ExportStatementType, payload)
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestPolicyPresenceVerifiesAStrictPresenceKeyAndNamesThePerson(t *testing.T) {
	policy, signer := presenceKey(t)
	verify := PolicyPresence(func() (contract.TrustPolicy, bool) { return policy, true })
	who, payload, err := verify(signedStatement(t, signer, "keys.json", time.Now()))
	if err != nil || who != "ada" || !bytes.Contains(payload, []byte(exportAction)) {
		t.Fatalf("verify gave %q %v", who, err)
	}
	if _, _, err := verify([]byte(`{"payloadType":"x"}`)); !errors.Is(err, ErrStatement) {
		t.Fatalf("a bad statement gave %v", err)
	}
	none := PolicyPresence(func() (contract.TrustPolicy, bool) { return contract.TrustPolicy{}, false })
	if _, _, err := none(nil); !errors.Is(err, ErrNoPresenceKey) {
		t.Fatalf("no policy gave %v", err)
	}
	noPresence := policy
	noPresence.Keys = []contract.TrustPolicyKeysItem{policy.Keys[0]}
	noPresence.Keys[0].Presence = false
	if _, _, err := PolicyPresence(func() (contract.TrustPolicy, bool) { return noPresence, true })(nil); !errors.Is(
		err, ErrNoPresenceKey) {
		t.Fatalf("a policy without a presence key gave %v", err)
	}
	unnamed := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{policy.Keys[0]}}
	unnamed.Keys[0].Person, unnamed.Keys[0].Label = "", "laptop"
	if got := whoOf(unnamed, string(unnamed.Keys[0].KeyID)); got != "laptop" {
		t.Fatalf("who of an unnamed key %q", got)
	}
	if got := whoOf(unnamed, "other"); got != "other" {
		t.Fatalf("who of an unknown key %q", got)
	}
}

func exportCall(t *testing.T, h http.Handler, name string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/crypto/export-keys", bytes.NewReader(body))
	if name != "" {
		r.Header.Set(ExportNameHeader, name)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// @obligation AC-60
func TestTheExportIsPresenceGatedBoundToItsNameAndNeverAnswersMaterial(t *testing.T) {
	var logged bytes.Buffer
	state := t.TempDir()
	w := started(t, Config{
		Env: envOf(map[string]string{memory.KeyEnv: hexKey(7)}), Log: slog.New(slog.NewJSONHandler(&logged, nil)),
		StateDir: state,
	})
	policy, signer := presenceKey(t)
	h := w.ExportHandler(PolicyPresence(func() (contract.TrustPolicy, bool) { return policy, true }))
	const name = "keys.json"
	if rec := exportCall(t, h, name, []byte("{}")); rec.Code != http.StatusForbidden {
		t.Fatalf("an unsigned statement gave %d", rec.Code)
	}
	other := signedStatement(t, signer, "other.json", time.Now())
	if rec := exportCall(t, h, name, other); rec.Code != http.StatusForbidden {
		t.Fatalf("a statement for another name gave %d", rec.Code)
	}
	stale := signedStatement(t, signer, name, time.Now().Add(-time.Hour))
	if rec := exportCall(t, h, name, stale); rec.Code != http.StatusForbidden {
		t.Fatalf("a stale statement gave %d", rec.Code)
	}
	rec := exportCall(t, h, name, signedStatement(t, signer, name, time.Now()))
	exported(t, rec, filepath.Join(state, "crypto", "exports", name),
		func() int { return exportCall(t, h, name, signedStatement(t, signer, name, time.Now())).Code })
	for _, text := range []string{rec.Body.String(), logged.String()} {
		if strings.Contains(text, hexKey(7)) || strings.Contains(text, base64.StdEncoding.EncodeToString(
			bytes.Repeat([]byte{7}, 32))) {
			t.Fatal("key material was answered or logged")
		}
	}
	if !strings.Contains(logged.String(), "crypto.export-keys") {
		t.Fatalf("the export was not logged: %s", logged.String())
	}
}

// exported checks the answer to a signed statement. Once the key store gives export material
// (keystore.Key.ForExport) the file is written and a second export to the path is refused; before, the export refuses
// naming the key id. Either way no material is answered.
func exported(t *testing.T, rec *httptest.ResponseRecorder, path string, again func() int) {
	t.Helper()
	switch rec.Code {
	case http.StatusOK:
		exportedFile(t, rec, path)
		if code := again(); code != http.StatusConflict {
			t.Fatalf("an existing path gave %d", code)
		}
	case http.StatusServiceUnavailable:
		if !strings.Contains(rec.Body.String(), string(liveID)) {
			t.Fatalf("export refused with %s", rec.Body)
		}
	default:
		t.Fatalf("a signed statement gave %d: %s", rec.Code, rec.Body)
	}
}

func TestTheExportRefusesAnUnreadableBody(t *testing.T) {
	w := started(t, Config{})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/crypto/export-keys", failingReader{})
	r.Header.Set(ExportNameHeader, "keys.json")
	rec := httptest.NewRecorder()
	w.ExportHandler(nil).ServeHTTP(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unreadable body gave %d", rec.Code)
	}
}

// exportedFile checks a written export: the answer names who, the key ids and the full path, and the file there is
// owner-only.
func exportedFile(t *testing.T, rec *httptest.ResponseRecorder, path string) {
	t.Helper()
	var got struct {
		Who  string `json:"who"`
		Path string `json:"path"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Who != tsPerson || got.Path != path ||
		!strings.Contains(rec.Body.String(), string(liveID)) {
		t.Fatalf("export answered %s, want who, the key ids and the path %s", rec.Body, path)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the export file %s is %v", path, err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("reset") }

// @obligation AC-60
// The request names only a file name: a name with "../", an absolute path, a separator, an empty name and a
// too-long name are each refused in one sentence and nothing is written; with no state folder there is nowhere to
// write and the export is refused.
func TestTheExportRefusesANameThatIsNotAPlainFileNameAndWritesNothing(t *testing.T) {
	parent := t.TempDir()
	state := filepath.Join(parent, "state")
	w := started(t, Config{Env: envOf(map[string]string{memory.KeyEnv: hexKey(7)}), StateDir: state})
	policy, signer := presenceKey(t)
	h := w.ExportHandler(PolicyPresence(func() (contract.TrustPolicy, bool) { return policy, true }))
	outside := filepath.Join(parent, "outside.json")
	for _, name := range []string{
		"../outside.json", "../../outside.json", outside, "sub/keys.json", "",
		strings.Repeat("k", 129),
	} {
		rec := exportCall(t, h, name, signedStatement(t, signer, name, time.Now()))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "plain file name") {
			t.Fatalf("the name %q gave %d %s", name, rec.Code, rec.Body)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("a refused name wrote outside the exports folder")
	}
	if entries, _ := os.ReadDir(filepath.Join(state, "crypto", "exports")); len(entries) != 0 {
		t.Fatalf("a refused name wrote %d files", len(entries))
	}
	memoryOnly := started(t, Config{}).ExportHandler(PolicyPresence(func() (contract.TrustPolicy, bool) {
		return policy, true
	}))
	rec := exportCall(t, memoryOnly, "keys.json", signedStatement(t, signer, "keys.json", time.Now()))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "state folder") {
		t.Fatalf("an export with no state folder gave %d %s", rec.Code, rec.Body)
	}
}
