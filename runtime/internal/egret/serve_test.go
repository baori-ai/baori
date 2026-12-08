package egret

import (
	"context"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// envOf returns an env lookup over a fixed map, so a test drives readConfig without touching the real environment.
func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// goodEnv is a full, valid connector environment: every required variable set and a real PKIX base64 document key.
func goodEnv(t *testing.T, statePath string) map[string]string {
	t.Helper()
	return map[string]string{
		keyEgretAddr:               egretAddr,
		"BAORI_ENROL_CODE":         enrolCode,
		keyConnState:               statePath,
		"BAORI_ENVIRONMENT":        envProduction,
		"BAORI_RELEASE":            "r1",
		"BAORI_EGRET_DOCUMENT_KEY": pkixBase64(t, newKey(t).Public()),
	}
}

// TestReadConfigRefusesMissingEnv proves readConfig refuses when a required variable is unset, naming the three it
// needs and never returning a half-built config.
func TestReadConfigRefusesMissingEnv(t *testing.T) {
	for _, missing := range []string{keyEgretAddr, "BAORI_ENROL_CODE", keyConnState} {
		values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
		delete(values, missing)
		_, err := readConfig(envOf(values))
		if err == nil {
			t.Fatalf("readConfig accepted a config missing %s", missing)
		}
		if !strings.Contains(err.Error(), keyEgretAddr) {
			t.Fatalf("the error did not name the required variables: %v", err)
		}
	}
}

// TestReadConfigRefusesAMissingSecretFile proves a secret named by a _FILE key that is not there reads as empty, so the
// connector refuses to start rather than run without its enrolment code.
func TestReadConfigRefusesAMissingSecretFile(t *testing.T) {
	values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
	delete(values, "BAORI_ENROL_CODE")
	values["BAORI_ENROL_CODE_FILE"] = filepath.Join(t.TempDir(), "absent")
	if _, err := readConfig(envOf(values)); err == nil {
		t.Fatalf("readConfig accepted a missing enrol-code secret file")
	}
}

// TestReadConfigReads proves readConfig reads every field and pins the document key from its base64 when the whole
// environment is present.
func TestReadConfigReads(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg, err := readConfig(envOf(goodEnv(t, statePath)))
	if err != nil {
		t.Fatalf("readConfig refused a full environment: %v", err)
	}
	if cfg.address != egretAddr || cfg.code != enrolCode || cfg.statePath != statePath {
		t.Fatalf("readConfig read the wrong fields: %+v", cfg)
	}
	if cfg.environment != envProduction || cfg.release != "r1" {
		t.Fatalf("readConfig read the wrong environment or release: %+v", cfg)
	}
	if cfg.documentKey == nil {
		t.Fatalf("readConfig pinned no document key")
	}
}

// TestReadConfigRefusesBadKey proves readConfig refuses a document key that is not base64, carrying the parse error.
func TestReadConfigRefusesBadKey(t *testing.T) {
	values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
	values["BAORI_EGRET_DOCUMENT_KEY"] = "not base64!!"
	_, err := readConfig(envOf(values))
	if err == nil || !strings.Contains(err.Error(), "not base64") {
		t.Fatalf("readConfig did not refuse a bad document key: %v", err)
	}
}

// TestPublicKeyRefusesBadBase64 proves publicKey refuses a value that is not base64 and says so.
func TestPublicKeyRefusesBadBase64(t *testing.T) {
	_, err := publicKey("@@@not base64@@@")
	if err == nil || !strings.Contains(err.Error(), "not base64") {
		t.Fatalf("publicKey accepted a value that is not base64: %v", err)
	}
}

// TestPublicKeyReadsAKey proves publicKey reads a real PKIX base64 key back into a public key.
func TestPublicKeyReadsAKey(t *testing.T) {
	key, err := publicKey(pkixBase64(t, newKey(t).Public()))
	if err != nil {
		t.Fatalf("publicKey refused a good key: %v", err)
	}
	if key == nil {
		t.Fatalf("publicKey returned no key")
	}
}

// TestBuildConnectorBuilds proves buildConnector enrols, confirms the two fingerprints supplied out of band, saves the
// trusted state and returns a connector over an HTTPS address.
func TestBuildConnectorBuilds(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg, err := readConfig(envOf(confirmedEnv(t, statePath)))
	if err != nil {
		t.Fatalf("reading the config: %v", err)
	}
	conn, err := buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)})
	if err != nil {
		t.Fatalf("buildConnector refused a good config: %v", err)
	}
	if conn == nil {
		t.Fatalf("buildConnector returned no connector")
	}
	state, err := NewFileStore(statePath).Load()
	if err != nil || state.Trust != Confirmed {
		t.Fatalf("buildConnector did not save a confirmed state: %+v err=%v", state, err)
	}
}

// TestBuildConnectorRefusesNonHTTPS proves buildConnector passes a non-HTTPS address through to the client, which
// refuses it: the connector is outbound over HTTPS alone.
func TestBuildConnectorRefusesNonHTTPS(t *testing.T) {
	cfg := buildCfg(t, "http://egret.example", filepath.Join(t.TempDir(), "state.json"))
	_, err := buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)})
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("buildConnector did not refuse a non-HTTPS address: %v", err)
	}
}

// TestBuildConnectorRefusesUnwritableState proves buildConnector fails when the state file cannot be written, so a
// connector that cannot persist its trust never starts.
func TestBuildConnectorRefusesUnwritableState(t *testing.T) {
	cfg := buildCfg(t, egretAddr, filepath.Join(t.TempDir(), "missing-dir", "state.json"))
	if _, err := buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)}); err == nil {
		t.Fatalf("buildConnector did not fail on an unwritable state path")
	}
}

// buildCfg makes a serveConfig over an address and state path with a real document key.
func buildCfg(t *testing.T, address, statePath string) serveConfig {
	t.Helper()
	return serveConfig{
		address: address, code: enrolCode, documentKey: newKey(t).Public(),
		statePath: statePath, environment: envProduction, release: "r1",
	}
}

// TestServeRefusesMissingEnv proves Serve returns the configuration error without building anything when a required
// variable is unset.
func TestServeRefusesMissingEnv(t *testing.T) {
	err := Serve(envOf(map[string]string{}), nil)
	if err == nil || !strings.Contains(err.Error(), keyEgretAddr) {
		t.Fatalf("Serve did not refuse an empty environment: %v", err)
	}
}

// TestServeRefusesNonHTTPS proves Serve reads a full configuration then fails at build when the address is not HTTPS,
// so the connector never enters its sync loop.
func TestServeRefusesNonHTTPS(t *testing.T) {
	values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
	values[keyEgretAddr] = "http://egret.example"
	if err := Serve(envOf(values), nil); !errors.Is(err, ErrRefused) {
		t.Fatalf("Serve did not refuse a non-HTTPS address: %v", err)
	}
}

// TestNonceShape proves nonce returns 32 lowercase hex characters, a 16-byte idempotency nonce.
func TestNonceShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		got := nonce()
		if len(got) != 32 {
			t.Fatalf("nonce was %d characters, want 32: %q", len(got), got)
		}
		if strings.Trim(got, "0123456789abcdef") != "" {
			t.Fatalf("nonce was not lowercase hex: %q", got)
		}
		seen[got] = true
	}
	if len(seen) != 2 {
		t.Fatalf("nonce repeated across calls")
	}
}

// TestRandomShape proves random stays within the unit interval the spread and backoff draw on.
func TestRandomShape(t *testing.T) {
	for i := 0; i < 64; i++ {
		got := random()
		if got < 0 || got >= 1 {
			t.Fatalf("random was %v, want within [0, 1)", got)
		}
	}
}

// TestEgretClientPinsTheCA proves the Egret client trusts a pinned CA given as PEM or as base64 of the PEM, refuses a
// value that is neither or holds no certificate, and with none trusts the system roots through the same Baori client.
func TestEgretClientPinsTheCA(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	pemText := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	for _, value := range []string{pemText, base64.StdEncoding.EncodeToString([]byte(pemText))} {
		client, err := egretClient(value)
		if err != nil {
			t.Fatalf("a pinned CA was refused: %v", err)
		}
		request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
		answer, err := client.Do(request)
		if err != nil {
			t.Fatalf("the pinned CA did not reach the server: %v", err)
		}
		_ = answer.Body.Close()
	}
	if _, err := egretClient("%%%"); err == nil {
		t.Fatalf("a CA that is neither PEM nor base64 was read")
	}
	if _, err := egretClient("-----BEGIN NOTHING-----"); err == nil {
		t.Fatalf("a CA with no certificate was read")
	}
	if client, err := egretClient(""); client == nil || err != nil || (serveConfig{}).httpClient() != http.DefaultClient {
		t.Fatalf("no CA did not give the Baori client over the system roots")
	}
	values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
	values["BAORI_EGRET_CA"] = "%%%"
	if _, err := readConfig(envOf(values)); err == nil {
		t.Fatalf("readConfig accepted a bad CA")
	}
}

// TestEnrolOnceSpendsTheCodeOnce proves the enrol request is sent the first time with the code and the server key,
// recorded as enrolled so a restart never sends it again, and a refused enrol stops the build with its named reason.
func TestEnrolOnceSpendsTheCodeOnce(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg, err := readConfig(envOf(goodEnv(t, statePath)))
	if err != nil {
		t.Fatalf("reading the config: %v", err)
	}
	var sent []EnrolRequest
	cfg.parts.Enrol = func(_ context.Context, _ *http.Client, request EnrolRequest) error {
		sent = append(sent, request)
		return nil
	}
	for i := 0; i < 2; i++ {
		if _, err := buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)}); err != nil {
			t.Fatalf("the build failed: %v", err)
		}
	}
	if len(sent) != 1 || sent[0].Code != enrolCode || sent[0].PublicKey == "" {
		t.Fatalf("the enrol request was not sent exactly once with the code and key: %+v", sent)
	}
	refusedCfg, _ := readConfig(envOf(goodEnv(t, filepath.Join(t.TempDir(), "state.json"))))
	refusedCfg.parts.Enrol = func(context.Context, *http.Client, EnrolRequest) error { return ErrCodeUsed }
	if _, err := buildConnector(context.Background(), refusedCfg, fixedClock{}); !errors.Is(err, ErrRefused) ||
		err.Error() != "enrol-code-used" {
		t.Fatalf("a refused enrol did not stop with its reason: %v", err)
	}
}

// TestRefreshIgnoresAStoreThatCannotLoad proves a failed read back keeps the marks the connector already reports.
func TestRefreshIgnoresAStoreThatCannotLoad(t *testing.T) {
	dir := t.TempDir()
	conn := NewConnector(nil, NewFileStore(dir), fixedClock{}, nil, nil)
	conn.SetReport(SyncReport{DesiredSeq: 3})
	conn.refresh()
	(&Connector{}).refresh()
	if conn.syncReport.DesiredSeq != 3 {
		t.Fatalf("a failed read back changed the report")
	}
}

// TestRunBuildsTheWiredParts proves run hands the settings to the wire, stops on a wire error, and uses the parts it
// gives.
func TestRunBuildsTheWiredParts(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	values := confirmedEnv(t, statePath)
	values[keyEgretAddr] = deadAddress(t)
	failed := errors.New("wire failed")
	if err := run(context.Background(), envOf(values), fixedClock{}, func(Settings) (Parts, error) {
		return Parts{}, failed
	}); !errors.Is(err, failed) {
		t.Fatalf("run did not stop on a wire error: %v", err)
	}
	var seen Settings
	ctx, cancel := context.WithCancel(context.Background())
	err := run(ctx, envOf(values), newCancelClock(time.Unix(1000, 0), cancel), func(s Settings) (Parts, error) {
		seen = s
		return Parts{}, nil
	})
	if err != nil || seen.Environment != envProduction || seen.Store == nil || seen.Env == nil {
		t.Fatalf("run did not hand the settings to the wire: %+v %v", seen, err)
	}
	custom := &http.Client{}
	if (serveConfig{http: custom}).httpClient() != custom {
		t.Fatalf("a pinned client was not used")
	}
}

// TestObservedCarriesRefusalShape proves the refusal fields of an observed state are checked as codes and numbers.
func TestObservedCarriesRefusalShape(t *testing.T) {
	good := ObservedState{
		Health: HealthOK, ContractVersion: ContractVersion, Refusals: Refusals{Signature: 1}, LastSeen: 5,
		LastRefusal: &LastRefusal{Code: "document-signature", CorrelationID: "abc123", At: 5},
	}
	if err := good.Valid(); err != nil {
		t.Fatalf("a good observed state was refused: %v", err)
	}
	for _, bad := range []ObservedState{
		{Health: HealthOK, LastRefusal: &LastRefusal{Code: "free text here"}},
		{Health: HealthOK, Refusals: Refusals{Replay: -1}},
		{Health: HealthOK, LastSeen: -1},
		{Health: HealthOK, ContractVersion: "2"},
	} {
		if bad.Valid() == nil {
			t.Fatalf("a bad observed state was accepted: %+v", bad)
		}
	}
}
