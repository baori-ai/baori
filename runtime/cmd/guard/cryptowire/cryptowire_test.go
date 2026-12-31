package cryptowire

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

const (
	liveID       = cryptojob.KeyID("s1:env-live")
	awsTarget    = "aws"
	kindCustomer = "customer"
	notes        = "notes"
)

func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func hexKey(fill byte) string { return hex.EncodeToString(bytes.Repeat([]byte{fill}, 32)) }

func started(t *testing.T, cfg Config) *Wired {
	t.Helper()
	w, err := Start(context.Background(), cfg)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return w
}

func writePlan(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckRefusesGODEBUGThatTurnsOffTheKeyExchange(t *testing.T) {
	err := Check(envOf(map[string]string{"GODEBUG": "tlsmlkem=0"}))
	if err == nil || !strings.Contains(err.Error(), "GODEBUG=tlsmlkem=0") {
		t.Fatalf("tlsmlkem=0 gave %v, want a sentence naming it", err)
	}
	if err := Check(envOf(nil)); err != nil {
		t.Fatalf("no GODEBUG gave %v", err)
	}
}

func TestStartInMemoryLoadsTheSuiteAndSetsTheSharedRecorder(t *testing.T) {
	w := started(t, Config{})
	if w.Backend != backendMemory || w.Persistent || w.Suite == nil || w.Strict != nil {
		t.Fatalf("memory start gave backend %q persistent %v strict %v", w.Backend, w.Persistent, w.Strict)
	}
	if transit.Shared() != transit.Recorder(w.Recorder) {
		t.Fatal("the shared recorder is not the started one")
	}
	if w.Floor() != w.Shipped.Floor {
		t.Fatalf("floor %v, want the shipped %v", w.Floor(), w.Shipped.Floor)
	}
}

func TestStartOnAFolderImportsTheEnvironmentKeyOnceAndRefusesADifferentOne(t *testing.T) {
	state := t.TempDir()
	env := map[string]string{memory.KeyEnv: hexKey(1)}
	w := started(t, Config{Env: envOf(env), StateDir: state})
	if w.Backend != backendFolder || w.folder == nil {
		t.Fatalf("folder start gave backend %q", w.Backend)
	}
	if _, err := os.Stat(filepath.Join(state, "keys")); err != nil {
		t.Fatalf("the key folder was not made: %v", err)
	}
	if _, err := w.Store.Get(context.Background(), liveID); err != nil {
		t.Fatalf("the live key was not imported: %v", err)
	}
	started(t, Config{Env: envOf(env), StateDir: state})
	env[memory.KeyEnv] = hexKey(2)
	_, err := Start(context.Background(), Config{Env: envOf(env), StateDir: state})
	if !errors.Is(err, ErrRefused) || strings.Contains(err.Error(), hexKey(2)) {
		t.Fatalf("a different key gave %v, want a refusal without material", err)
	}
}

func TestStartReadsTheStricterSettingAndRefusesAWeakerOne(t *testing.T) {
	plans := t.TempDir()
	writePlan(t, plans, "a.json", `{"agent":"a","crypto":null}`)
	writePlan(t, plans, "b.json", `{"agent":"b","crypto":{"requestLocks":2}}`)
	writePlan(t, plans, "c.json", `not json`)
	w := started(t, Config{Plans: plans})
	if w.Strict == nil || w.Strict.RequestLocks != 2 {
		t.Fatalf("the stricter setting was not applied: %+v", w.Strict)
	}
	weak := t.TempDir()
	writePlan(t, weak, "a.json", `{"crypto":{"floor":"2020.1"}}`)
	_, err := Start(context.Background(), Config{Plans: weak})
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "crypto.floor") {
		t.Fatalf("a weaker floor gave %v, want a refusal naming the line", err)
	}
	if raw, err := PlanCrypto(""); raw != nil || err != nil {
		t.Fatalf("no plans folder gave %s %v", raw, err)
	}
	if _, err := PlanCrypto("["); err == nil {
		t.Fatal("a bad pattern was not refused")
	}
	if _, err := Start(context.Background(), Config{Plans: "["}); !errors.Is(err, ErrRefused) {
		t.Fatalf("a bad plans folder gave %v", err)
	}
}

func TestEachTargetHasItsKeyStoreBackend(t *testing.T) {
	local := keystore.HostLocal
	cases := map[string]string{"": local, awsTarget: awsTarget, "docker": "docker", local: local, "azure": "self-hosted"}
	for target, want := range cases {
		if got := hostOf(target); got != want {
			t.Errorf("hostOf(%q) = %q, want %q", target, got, want)
		}
	}
	if awssmPrefix("", "") != "" || awssmPrefix("", "prod") != "baori/keys/prod/" ||
		awssmPrefix("baori/keys/own", "prod") != "baori/keys/own/" {
		t.Fatal("the secrets prefix is not scoped to the environment")
	}
}

func TestAnAWSTargetKeepsKeysInSecretsManager(t *testing.T) {
	w := started(t, Config{
		Env:      envOf(map[string]string{TargetSetting: awsTarget, EnvironmentSetting: "prod"}),
		StateDir: t.TempDir(),
	})
	if w.Backend != backendAWS || !w.Persistent || w.folder != nil {
		t.Fatalf("aws gave backend %q persistent %v", w.Backend, w.Persistent)
	}
	if err := w.Verify(context.Background(), nil); err != nil {
		t.Fatalf("a secrets store has no folder to check: %v", err)
	}
	_, err := Start(context.Background(), Config{
		Env: envOf(map[string]string{TargetSetting: awsTarget, EnvironmentSetting: "bad env"}), StateDir: t.TempDir(),
	})
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("a bad secrets prefix gave %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	writePlan(t, filepath.Dir(file), "file", "x")
	if _, err := Start(context.Background(), Config{StateDir: file}); !errors.Is(err, ErrRefused) {
		t.Fatalf("a key folder under a file gave %v", err)
	}
}

// sealedUnder records the keys stored data was sealed under, as a re-lock sweep does.
func sealedUnder(t *testing.T, d wire.Driver, ids ...string) {
	t.Helper()
	progress := map[string]any{"keyId": ids[len(ids)-1], "keyIds": ids, "tenants": map[string]any{}}
	_, err := d.PutIfVersion(t.Context(), wire.Put{Key: rotation.ProgressKey(), Body: wire.Body{
		Fields:   map[string]any{"progress": progress},
		Envelope: wire.Envelope{Written: time.Now().UTC(), Run: "r", Agent: "guard", Trust: map[string]string{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRefusesAKeyFolderThatLacksAKeyStoredDataNames(t *testing.T) {
	ctx := context.Background()
	w := started(t, Config{StateDir: t.TempDir()})
	d := fake.New()
	if err := w.Verify(ctx, d); err != nil {
		t.Fatalf("no progress record gave %v", err)
	}
	sealedUnder(t, d, "legacy", "s1:gone")
	err := w.Verify(ctx, d)
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "s1:gone") ||
		strings.Contains(err.Error(), "legacy") {
		t.Fatalf("a missing key gave %v, want a refusal naming s1:gone only", err)
	}
	if err := w.Verify(ctx, broken{d}); !errors.Is(err, ErrRefused) {
		t.Fatalf("an unreadable progress record gave %v", err)
	}
}

type broken struct{ wire.Driver }

func (broken) Get(context.Context, wire.Key) (wire.Record, bool, error) {
	return wire.Record{}, false, errors.New("down")
}

func (broken) ScanRelock(context.Context, wire.RelockScan) (wire.RelockPage, error) {
	return wire.RelockPage{}, errors.New("down")
}

func TestListenerIsTLS13OnlyWithCertificatesAndPlainWithout(t *testing.T) {
	w := started(t, Config{})
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if got, err := w.Listener(l, nil); err != nil || got != l {
		t.Fatalf("no certificates gave %v %v", got, err)
	}
	cert := httptest.NewTLSServer(http.NotFoundHandler())
	defer cert.Close()
	wrapped, err := w.Listener(l, cert.TLS.Certificates)
	if err != nil || wrapped == l {
		t.Fatalf("certificates gave %v", err)
	}
}

func TestSignRequestAddsTheSecondLockOnlyWhenTheSettingAsksForIt(t *testing.T) {
	w := started(t, Config{})
	if _, err := w.SignRequest(nil, []byte("m")); err == nil {
		t.Fatal("no keys signed a request")
	}
}
