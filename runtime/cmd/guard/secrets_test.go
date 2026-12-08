package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/secrets"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// canaryURL is a Postgres address whose password must reach no refusal.
const canaryURL = "postgres://nobody:canary-password@127.0.0.1:1/db" //nolint:gosec // a planted test value

const (
	oldModelKey = "mistral-OLD-planted"
	newModelKey = "mistral-NEW-planted"
)

// secretsGuard is a guard whose secrets come from a folder, on a clock the test moves, logging to a buffer.
type secretsGuard struct {
	t     *testing.T
	dir   string
	clock *scheduler.ManualClock
	logs  *bytes.Buffer
	s     serving
}

func newSecretsGuard(t *testing.T, env map[string]string) *secretsGuard {
	t.Helper()
	g := &secretsGuard{t: t, dir: t.TempDir(), clock: scheduler.NewManualClock(slotAt(9)), logs: &bytes.Buffer{}}
	parsed, err := parseServe([]string{"--models-live", "--mode=live", "--secrets=" + g.dir})
	if err != nil {
		t.Fatal(err)
	}
	read := func(key string) string { return env[key] }
	parsed.store = filepath.Join(t.TempDir(), "storage", "baori.db") // its key folder is the test's own
	g.s = serving{options: parsed, logger: slogTo(g.logs), clock: g.clock, env: read}
	withSecrets(&g.s)
	return g
}

func (g *secretsGuard) put(name, value string) {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.dir, name), []byte(value+"\n"), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

func (g *secretsGuard) pass(d time.Duration) {
	g.clock.Set(g.clock.Now().Add(d))
}

// clean says no planted value reached the guard's log.
func (g *secretsGuard) clean(planted ...string) {
	g.t.Helper()
	for _, value := range planted {
		if strings.Contains(g.logs.String(), value) {
			g.t.Errorf("a secret value reached the log: %s", g.logs)
		}
	}
}

func memoryKeys(t *testing.T) (string, string) {
	t.Helper()
	first, _ := memoryrules.SessionKey(rand.Reader)
	second, _ := memoryrules.SessionKey(rand.Reader)
	return hex.EncodeToString(first), hex.EncodeToString(second)
}

func TestAC35ARotatedModelKeyInTheFileSourceIsUsedAfterFiveMinutesWithNoRestart(t *testing.T) {
	g := newSecretsGuard(t, map[string]string{mistralKey: "environment-loses"})
	g.put(mistralKey, oldModelKey)
	server := vendortest.New(mistralHost)
	t.Cleanup(server.Close)
	fence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(mistralHost, "203.0.113.20"), Dial: server.Dial, Roots: server.Roots(),
	}
	caller, err := fencedCallerOf(g.s, compatibleTable("https://"+mistralHost+"/v1", mistralHost), "mistral", fence)
	if err != nil {
		t.Fatal(err)
	}
	server.Script(vendortest.Answer{Body: fencedAnswer}, vendortest.Answer{Body: fencedAnswer},
		vendortest.Answer{Body: fencedAnswer})
	req := models.Request{Model: "m", Input: map[string]any{}, Schema: json.RawMessage(`{}`), MaxTokens: 9}
	caller.Call(context.Background(), req)
	g.put(mistralKey, newModelKey)
	g.pass(secrets.Cache - time.Second)
	caller.Call(context.Background(), req)
	g.pass(time.Second)
	caller.Call(context.Background(), req)
	seen := server.Seen()
	if len(seen) != 3 || seen[0].Header.Get("authorization") != "Bearer "+oldModelKey ||
		seen[1].Header.Get("authorization") != "Bearer "+oldModelKey ||
		seen[2].Header.Get("authorization") != "Bearer "+newModelKey {
		t.Errorf("the keys sent: %+v", seen)
	}
	g.clean(oldModelKey, newModelKey)
}

// A memory key changes through the key store's rotation, then a restart: new fields seal under the new stored key
// alone, a field sealed before the change still opens, and a memory key changed in the file source is refused at the
// next start rather than silently sealing under other bytes under the same key id.
func TestAC35ARotatedMemoryKeyInTheKeyStoreSealsAfterARestart(t *testing.T) {
	g := newSecretsGuard(t, nil)
	every := memoryKeyPeriod(t)
	g.clock.Set(time.Now().Add(-every - rotation.DefaultAnnounceLead - time.Hour)) // the new key is announced by now
	old, other := memoryKeys(t)
	g.put(memoryrules.KeyEnv, old)
	context := []byte("bound")
	before, _ := g.started().Sealer.SealValue("ada@example.com", context)
	g.pass(every)
	if err := g.s.crypto.Rotate(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	g.pass(rotation.DefaultAnnounceLead)
	g.s.crypto = nil // the restart
	restarted := g.started()
	rotated := currentMemoryKey(t, g.s.crypto.Store)
	after := sealed(t, restarted.Sealer)
	if opensUnder(t, rotated, after, context) != nil || opensUnder(t, storedEnvKey(t, old), after, context) == nil {
		t.Error("after the rotation a new field is not sealed under the rotated key alone")
	}
	if opened, err := restarted.Sealer.OpenValue(before, context); opened != "ada@example.com" || err != nil {
		t.Errorf("a field sealed before the rotation gave %v %v", opened, err)
	}
	g.put(memoryrules.KeyEnv, other)
	g.pass(secrets.Cache)
	g.s.crypto = nil
	if _, err := startCrypto(t.Context(), &g.s); err == nil || !strings.Contains(err.Error(), string(envimport.LiveID)) {
		t.Errorf("a memory key changed in the file source gave %v", err)
	}
	g.clean(old, other)
}

// memoryKeyPeriod is the shipped suite's memory key change period.
func memoryKeyPeriod(t *testing.T) time.Duration {
	t.Helper()
	shipped, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	return shipped.Rotation.MemoryKey
}

// currentMemoryKey is the one current memory key of a key store, which must be one its rotation made.
func currentMemoryKey(t *testing.T, store keystore.Store) keystore.Key {
	t.Helper()
	current, err := store.Current(t.Context(), keystore.PurposeMemorySeal, time.Now())
	if err != nil || len(current) != 1 || current[0].ID == envimport.LiveID {
		t.Fatalf("after the rotation the current memory key is %+v, %v", current, err)
	}
	return current[0]
}

// started starts the guard's cryptography on its key folder, then its live memory store.
func (g *secretsGuard) started() *memorystep.Store {
	g.t.Helper()
	if _, err := startCrypto(g.t.Context(), &g.s); err != nil {
		g.t.Fatal(err)
	}
	store, err := memoryOf(g.s)
	if err != nil {
		g.t.Fatal(err)
	}
	return store
}

// storedEnvKey is the key store key envimport makes of an environment memory key: its bytes under s1:env-live.
func storedEnvKey(t *testing.T, root string) keystore.Key {
	t.Helper()
	material, _ := hex.DecodeString(root)
	store := keystore.Open(keystore.Memory())
	if _, err := envimport.Import(t.Context(), store, func(name string) string {
		if name == memoryrules.KeyEnv {
			return root
		}
		return ""
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	k, err := store.Get(t.Context(), envimport.LiveID)
	if err != nil || !keystore.Holds(k, material) {
		t.Fatalf("the stored environment key: %v", err)
	}
	return k
}

func sealed(t *testing.T, sealer *memoryrules.Sealer) string {
	t.Helper()
	text, err := sealer.SealValue("bo@example.com", []byte("bound"))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// opensUnder opens a sealed value with a sealer over the one key store key given.
func opensUnder(t *testing.T, k keystore.Key, text string, context []byte) error {
	t.Helper()
	secret, err := k.Secret(time.Time{}, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = memoryrules.NewKeyed(sealing.NewRing(secret), rand.Reader).OpenValue(text, context)
	return err
}

func TestAC41ATicketAndARunInputFromBeforeAMemoryKeyRotationStillOpenAfterIt(t *testing.T) {
	g := newSecretsGuard(t, nil)
	old, current := memoryKeys(t)
	g.put(memoryrules.KeyEnv, old)
	g.s.kept = &kept{kind: embedded.Name}
	keys, err := ticketKeys(g.s)
	if err != nil {
		t.Fatal(err)
	}
	ref := tickets.Ref{RunID: "run_1", Path: "verify", Attempt: 1, Deadline: g.clock.Now().Add(time.Hour)}
	token := tickets.Token(keys()[0], ref)
	inputs, err := inputRotation(g.s, func(k memoryrules.Keys) []byte { return k.Input })
	if err != nil {
		t.Fatal(err)
	}
	sealer, _ := memoryrules.NewRotating(inputs, rand.Reader)
	input, _ := sealer.SealValue(map[string]any{"orderId": "o-1"}, []byte("run_1"))
	g.put(memoryrules.KeyEnv, current)
	g.put(memoryrules.PreviousKeyEnv, old)
	g.pass(secrets.Cache)
	if len(keys()) != 2 {
		t.Fatalf("after the rotation there are %d ticket keys", len(keys()))
	}
	if opened, err := tickets.OpenUnder(keys(), token, g.clock.Now()); err != nil || opened.RunID != ref.RunID {
		t.Errorf("the ticket gave %+v %v", opened, err)
	}
	if opened, err := sealer.OpenValue(input, []byte("run_1")); err != nil || opened == nil {
		t.Errorf("the run input gave %v %v", opened, err)
	}
	g.clean(old, current)
}

func TestAC43AC45ALivePostgresGuardRefusesToStartNamingTheMemoryKeyAndWhereItLooked(t *testing.T) {
	cases := map[string]func(g *secretsGuard){
		"missing from both": func(*secretsGuard) {},
		"an empty file":     func(g *secretsGuard) { g.put(memoryrules.KeyEnv, " ") },
		"an unreadable file": func(g *secretsGuard) {
			if err := os.Mkdir(filepath.Join(g.dir, memoryrules.KeyEnv), 0o700); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			inProject(t, "storage/\n")
			writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
			writeFile(t, ".baori/connections.json", postgresConnections)
			g := newSecretsGuard(t, map[string]string{"DB_URL": canaryURL})
			g.s.options.store, g.s.options.storeConfig = embedded.DefaultPath, storeChoice
			g.s.options.connections, g.s.options.mode = connectionsFile, engine.ModeLive
			arrange(g)
			_, err := startStore(context.Background(), &g.s)
			where := filepath.Join(g.dir, memoryrules.KeyEnv)
			if err == nil || !strings.Contains(err.Error(), memoryrules.KeyEnv) || !strings.Contains(err.Error(), where) ||
				strings.Contains(err.Error(), "canary") {
				t.Fatalf("the guard gave %v", err)
			}
			if name == "missing from both" && !strings.Contains(err.Error(), "the environment variable "+memoryrules.KeyEnv) {
				t.Errorf("the refusal does not name the environment: %v", err)
			}
		})
	}
}

// plantedGuard serves a slow agent on its embedded store with planted secrets in its secrets folder, the memory key
// among them, and gives the ticket the parked step carried.
func plantedGuard(t *testing.T, planted map[string]string) (*wakeGuard, chan workerwire.Ticket) {
	t.Helper()
	g := newWakeGuard(t, map[string]string{"slow": slowPlan}, routesOf(slowRoute))
	g.options.secrets = t.TempDir()
	for name, value := range planted {
		if err := os.WriteFile(filepath.Join(g.options.secrets, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	held := make(chan workerwire.Ticket, 1)
	stub := workertest.New()
	stub.On("verify", workertest.Script{
		Execute: func(_ context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
			if req.Ticket != nil {
				held <- *req.Ticket
			}
			return workerwire.ExecuteResponse{Parked: true}, nil
		},
	})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	g.options.worker = worker.URL
	return g, held
}

func TestAC46NoPlantedSecretReachesALogAnErrorAnEventACardOrAResponseOfTestsTwoNineAndEleven(t *testing.T) {
	memoryKey, _ := memoryKeys(t)
	planted := map[string]string{memoryrules.KeyEnv: memoryKey, mistralKey: oldModelKey}
	g, held := plantedGuard(t, planted)
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	if err := startSlowTools(s, e, api); err != nil {
		t.Fatal(err)
	}
	said := []string{apiPost(api.Handler(), "/api/runs", `{"agent":"slow"}`).Body.String()}
	ticket := <-held
	e.Wait()
	_, token, _ := strings.Cut(ticket.URL, tickets.Path)
	path := tickets.Path + token
	for range 2 {
		said = append(said, apiPost(api.Handler(), path, `{"verified":true}`).Body.String())
	}
	e.Wait()
	text := seenOf(t, s, opened, said) + g.logs.String()
	for name, value := range planted {
		if strings.Contains(text, value) {
			t.Errorf("the planted %s reached a log, an event, a card or a response", name)
		}
	}
}

// seenOf gives every response, event and the run status card of the run the first response started, as text.
func seenOf(t *testing.T, s serving, opened kept, said []string) string {
	t.Helper()
	var runID struct {
		RunID string `json:"runId"`
	}
	_ = json.Unmarshal([]byte(said[0]), &runID)
	found, _ := opened.Events(runID.RunID, 0)
	text := strings.Join(said, "\n")
	for _, event := range found {
		data, _ := json.Marshal(event)
		text += string(data)
	}
	card, _ := storeOf(s).(interface{ RunStatus(string) (string, bool) }).RunStatus(runID.RunID)
	if card != "completed" || len(found) == 0 {
		t.Fatalf("the run card reads %q after %d events", card, len(found))
	}
	return text + card
}
