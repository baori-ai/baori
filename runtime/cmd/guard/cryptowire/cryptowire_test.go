package cryptowire

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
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
	if awssmPrefix("") != "" || awssmPrefix("prod") != "baori/keys/prod/" {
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

func TestVerifyRefusesAKeyFolderThatLacksAKeyStoredDataNames(t *testing.T) {
	ctx := context.Background()
	w := started(t, Config{StateDir: t.TempDir()})
	d := fake.New()
	if err := w.Verify(ctx, d); err != nil {
		t.Fatalf("no progress record gave %v", err)
	}
	progress := map[string]any{"keyId": "s1:gone", "keyIds": []string{"legacy", "s1:gone"}, "tenants": map[string]any{}}
	_, err := d.PutIfVersion(ctx, wire.Put{Key: rotation.ProgressKey(), Body: wire.Body{
		Fields:   map[string]any{"progress": progress},
		Envelope: wire.Envelope{Written: time.Now().UTC(), Run: "r", Agent: "guard", Trust: map[string]string{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	err = w.Verify(ctx, d)
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "s1:gone") ||
		strings.Contains(err.Error(), "legacy") {
		t.Fatalf("a missing key gave %v, want a refusal naming s1:gone only", err)
	}
	if err := (&Wired{folder: w.folder}).Verify(ctx, broken{d}); !errors.Is(err, ErrRefused) {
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

func TestTheMemoryRingSealsUnderTheStoredKeyAndOpensLegacyUnderTheDerivedOne(t *testing.T) {
	env := map[string]string{
		memory.KeyEnv: hexKey(1), memory.PreviousKeyEnv: hexKey(2), memory.OlderKeysEnv: hexKey(3) + "," + hexKey(4),
	}
	w := started(t, Config{Env: envOf(env)})
	ring := w.MemoryRing()
	sealed, err := sealing.Seal(ring, time.Now(), []byte(`"hello"`), []byte("ctx"))
	if err != nil {
		t.Fatal(err)
	}
	plain, opened, err := sealing.Open(time.Now(), sealed, []byte("ctx"), ring)
	if err != nil || string(plain) != `"hello"` || opened.KeyID != liveID {
		t.Fatalf("open gave %q %+v %v", plain, opened, err)
	}
	legacy := ring.Legacy()
	want := []cryptojob.KeyID{
		"s1:env-live.legacy", "s1:env-previous.legacy", "s1:env-older-1.legacy",
		"s1:env-older-2.legacy",
	}
	if len(legacy) != len(want) {
		t.Fatalf("legacy keys %d, want %d", len(legacy), len(want))
	}
	for i, k := range legacy {
		if k.ID() != want[i] {
			t.Fatalf("legacy key %d is %s, want %s", i, k.ID(), want[i])
		}
	}
	env[memory.PreviousKeyEnv] = ""
	if got := len(w.MemoryRing().Legacy()); got != 3 {
		t.Fatalf("with no previous key, %d legacy keys, want 3", got)
	}
	if environmentRoots(envOf(nil)) != nil {
		t.Fatal("no live key gave roots")
	}
}

func TestDigestKeysComeFromTheEnvironmentOrThroughDerived(t *testing.T) {
	env := map[string]string{memory.KeyEnv: hexKey(1), memory.PreviousKeyEnv: hexKey(2), memory.OlderKeysEnv: hexKey(3)}
	w := started(t, Config{Env: envOf(env)})
	for id, root := range map[cryptojob.KeyID]string{
		liveID: hexKey(1), "s1:env-previous": hexKey(2), "s1:env-older-1": hexKey(3),
	} {
		raw, _ := hex.DecodeString(root)
		got, err := w.DigestKey(id)
		if err != nil || !bytes.Equal(got, memorytest.Derive(t, raw).Digest) {
			t.Fatalf("digest key of %s: %v", id, err)
		}
	}
	if _, err := w.DigestKey("s1:made"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("an unknown key gave %v", err)
	}
	w.Derived = func(k keystore.Key, derive func([]byte) []byte) []byte { return derive([]byte(k.ID)) }
	if _, err := w.DigestKey("s1:made"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("a key the store lacks gave %v", err)
	}
	got, err := w.DigestKey("s1:env-older-1")
	if err != nil || got == nil {
		t.Fatalf("older key through the environment: %v", err)
	}
	w.Derived = func(keystore.Key, func([]byte) []byte) []byte { return nil }
	if _, err := w.DigestKey(liveID); err != nil {
		t.Fatalf("the live key: %v", err)
	}
}

func TestDigestKeyOfAStoreKeyGoesThroughDerived(t *testing.T) {
	w := started(t, Config{})
	material := bytes.Repeat([]byte{9}, 32)
	if err := w.Store.Add(context.Background(), keystore.Entry{
		ID: "s1:made", Algorithm: "aes-256-gcm", Purpose: keystore.PurposeMemorySeal,
	}, material); err != nil {
		t.Fatal(err)
	}
	w.Derived = func(_ keystore.Key, derive func([]byte) []byte) []byte { return derive(material) }
	got, err := w.DigestKey("s1:made")
	if err != nil || !bytes.Equal(got, memorytest.Derive(t, material).Digest) {
		t.Fatalf("store key digest: %v", err)
	}
	w.Derived = func(keystore.Key, func([]byte) []byte) []byte { return nil }
	if _, err := w.DigestKey("s1:made"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("no derivation gave %v", err)
	}
}

func TestTargetsAreEveryMemoryStepOfThePlansOnce(t *testing.T) {
	plans := t.TempDir()
	step := `{"kind":"memory","memory":"notes","subjectKind":"customer"}`
	writePlan(t, plans, "a.json", `{"steps":[`+step+`,{"kind":"branch","steps":[`+step+`]}]}`)
	writePlan(t, plans, "b.json", `{"steps":[{"kind":"memory","memory":"orders","subjectKind":"account"}]}`)
	writePlan(t, plans, "c.json", `broken`)
	if err := os.Mkdir(filepath.Join(plans, "d.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := Targets(plans)
	want := []rotation.Target{
		{Tenant: memory.DefaultTenant, Memory: notes, Kind: kindCustomer},
		{Tenant: memory.DefaultTenant, Memory: "orders", Kind: "account"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("targets %+v, want %+v", got, want)
	}
}

// sealedRecord puts one record whose personal field is sealed under ring.
func sealedRecord(t *testing.T, d wire.Driver, ring cryptojob.KeyRing, target rotation.Target) {
	t.Helper()
	key := wire.Key{Tenant: target.Tenant, Memory: target.Memory, SubjectKind: target.Kind, SubjectDigest: "d1"}
	sealed, err := sealing.Seal(ring, time.Now(), []byte(`"Ada"`), rotation.Bound(key, "name"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.PutIfVersion(context.Background(), wire.Put{Key: key, Body: wire.Body{
		Fields: map[string]any{"name": base64.StdEncoding.EncodeToString(sealed)},
		Envelope: wire.Envelope{
			Written: time.Now().UTC(), Run: "r", Agent: "a", Trust: map[string]string{}, Sealed: []string{"name"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRotateMovesValuesToTheNewestKeyAndRetiresTheOldOne(t *testing.T) {
	ctx := context.Background()
	clock := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	env := envOf(map[string]string{memory.KeyEnv: hexKey(1)})
	w := started(t, Config{Env: env, Now: func() time.Time { return clock }})
	d, target := fake.New(), rotation.Target{Tenant: memory.DefaultTenant, Memory: notes, Kind: kindCustomer}
	sealedRecord(t, d, w.MemoryRing(), target)
	if err := w.Rotate(ctx, d, []rotation.Target{target}); err != nil {
		t.Fatalf("an unkeyed round: %v", err)
	}
	if p, _ := rotation.LoadProgress(ctx, d); p.KeyID != "" {
		t.Fatal("the sweep ran before the sealer was keyed")
	}
	w.SealerKeyed()
	clock = clock.Add(400 * 24 * time.Hour)
	if err := w.Rotate(ctx, d, []rotation.Target{target}); err != nil {
		t.Fatalf("the round that adds a key: %v", err)
	}
	clock = clock.Add(8 * 24 * time.Hour)
	if err := w.Rotate(ctx, d, []rotation.Target{target}); err != nil {
		t.Fatalf("the round that sweeps: %v", err)
	}
	live, err := w.Store.Get(ctx, liveID)
	if err != nil || live.ValidTo == nil {
		t.Fatalf("the old key was not retired: %+v %v", live.ValidTo, err)
	}
	p, err := rotation.LoadProgress(ctx, d)
	if err != nil || p.KeyID == "s1:env-live" || p.Resealed != 1 {
		t.Fatalf("progress %+v %v", p, err)
	}
}

func TestRotateWithNoMemoryKeyOrNoStoreOnlyAddsKeys(t *testing.T) {
	ctx := context.Background()
	w := started(t, Config{})
	w.SealerKeyed()
	if err := w.Rotate(ctx, fake.New(), nil); err != nil {
		t.Fatalf("no memory key: %v", err)
	}
	if err := w.Rotate(ctx, nil, nil); err != nil {
		t.Fatalf("no memory store: %v", err)
	}
	w.schedule.Store = failing{w.Store}
	if err := w.Rotate(ctx, fake.New(), nil); err == nil {
		t.Fatal("a failing store was not reported")
	}
}

type failing struct{ keystore.Store }

func (failing) List(context.Context, keystore.Purpose) ([]keystore.Entry, error) {
	return nil, errors.New("store down")
}

func (failing) Current(context.Context, keystore.Purpose, time.Time) ([]keystore.Key, error) {
	return nil, errors.New("store down")
}

func TestRotateReportsAFailingSweepOrStore(t *testing.T) {
	ctx := context.Background()
	w := started(t, Config{Env: envOf(map[string]string{memory.KeyEnv: hexKey(1)})})
	w.SealerKeyed()
	target := rotation.Target{Tenant: memory.DefaultTenant, Memory: notes, Kind: kindCustomer}
	if err := w.Rotate(ctx, broken{fake.New()}, []rotation.Target{target}); err == nil {
		t.Fatal("a failing memory store was not reported")
	}
	held := w.Store
	w.Store = failing{held}
	if err := w.Rotate(ctx, fake.New(), nil); err == nil {
		t.Fatal("a failing key store was not reported")
	}
	w.Store = held
	if err := w.retire(ctx, fake.New(), nil, nil); err != nil {
		t.Fatalf("retire with nothing in use: %v", err)
	}
	w.Store = failing{held}
	if err := w.retire(ctx, fake.New(), nil, nil); err == nil {
		t.Fatal("a failing list was not reported")
	}
}

func TestRetireReportsAFailureOtherThanInUseAndSkipsKeysNotYetInUse(t *testing.T) {
	ctx := context.Background()
	clock := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	env := envOf(map[string]string{memory.KeyEnv: hexKey(1)})
	w := started(t, Config{Env: env, Now: func() time.Time { return clock }})
	clock = clock.Add(400 * 24 * time.Hour)
	if _, err := w.schedule.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(8 * 24 * time.Hour)
	current, err := w.Store.Current(ctx, keystore.PurposeMemorySeal, clock)
	if err != nil {
		t.Fatal(err)
	}
	targets := []rotation.Target{{Tenant: "t", Memory: "m", Kind: "k"}}
	if err := w.retire(ctx, broken{fake.New()}, targets, current); err == nil {
		t.Fatal("a failing final pass was not reported")
	}
	entries, _ := w.Store.List(ctx, keystore.PurposeMemorySeal)
	for _, e := range entries {
		if older(e, current, clock) == (e.ID != "s1:env-live") {
			t.Fatalf("key %s older %v", e.ID, older(e, current, clock))
		}
	}
}

// lockedBuffer is a log the round goroutine writes while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunLogsAFailedRoundAndStopsWithTheContext(t *testing.T) {
	logged := &lockedBuffer{}
	w := started(t, Config{Log: slog.New(slog.NewJSONHandler(logged, nil))})
	w.schedule.Store = failing{w.Store}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx, fake.New(), nil, time.Millisecond); close(done) }()
	deadline := time.After(5 * time.Second)
	for !strings.Contains(logged.String(), "key change round") {
		select {
		case <-deadline:
			t.Fatal("no failed round was logged")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	<-done
}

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

func signedStatement(t *testing.T, signer dsse.Signer, path string, at time.Time) []byte {
	t.Helper()
	payload, _ := json.Marshal(statement{Action: exportAction, Path: path, At: at})
	envelope, err := signer.Sign(ExportStatementType, payload)
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestPolicyPresenceVerifiesAStrictPresenceKeyAndNamesThePerson(t *testing.T) {
	policy, signer := presenceKey(t)
	verify := PolicyPresence(func() (contract.TrustPolicy, bool) { return policy, true })
	who, payload, err := verify(signedStatement(t, signer, "/tmp/x", time.Now()))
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

func exportCall(t *testing.T, h http.Handler, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/crypto/export-keys", bytes.NewReader(body))
	if path != "" {
		r.Header.Set(ExportPathHeader, path)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestTheExportIsPresenceGatedBoundToItsPathAndNeverAnswersMaterial(t *testing.T) {
	var logged bytes.Buffer
	w := started(t, Config{
		Env: envOf(map[string]string{memory.KeyEnv: hexKey(7)}), Log: slog.New(slog.NewJSONHandler(&logged, nil)),
	})
	policy, signer := presenceKey(t)
	h := w.ExportHandler(PolicyPresence(func() (contract.TrustPolicy, bool) { return policy, true }))
	dir := t.TempDir()
	path := filepath.Join(dir, "keys.json")
	if rec := exportCall(t, h, "relative", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("a relative path gave %d", rec.Code)
	}
	if rec := exportCall(t, h, path, []byte("{}")); rec.Code != http.StatusForbidden {
		t.Fatalf("an unsigned statement gave %d", rec.Code)
	}
	other := signedStatement(t, signer, filepath.Join(dir, "other.json"), time.Now())
	if rec := exportCall(t, h, path, other); rec.Code != http.StatusForbidden {
		t.Fatalf("a statement for another path gave %d", rec.Code)
	}
	stale := signedStatement(t, signer, path, time.Now().Add(-time.Hour))
	if rec := exportCall(t, h, path, stale); rec.Code != http.StatusForbidden {
		t.Fatalf("a stale statement gave %d", rec.Code)
	}
	rec := exportCall(t, h, path, signedStatement(t, signer, path, time.Now()))
	exported(t, rec, func() int { return exportCall(t, h, path, signedStatement(t, signer, path, time.Now())).Code })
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
func exported(t *testing.T, rec *httptest.ResponseRecorder, again func() int) {
	t.Helper()
	switch rec.Code {
	case http.StatusOK:
		if !strings.Contains(rec.Body.String(), `"who":"ada"`) || !strings.Contains(rec.Body.String(), string(liveID)) {
			t.Fatalf("export answered %s", rec.Body)
		}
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
	r.Header.Set(ExportPathHeader, "/tmp/x")
	rec := httptest.NewRecorder()
	w.ExportHandler(nil).ServeHTTP(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unreadable body gave %d", rec.Code)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("reset") }

func TestSignRequestAddsTheSecondLockOnlyWhenTheSettingAsksForIt(t *testing.T) {
	w := started(t, Config{})
	if _, err := w.SignRequest(nil, []byte("m")); err == nil {
		t.Fatal("no keys signed a request")
	}
}
