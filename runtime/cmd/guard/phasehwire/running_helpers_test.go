package phasehwire_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// momoPlan is Momo's plan as the guard loads it from its plans folder: a run of it waits for a person.
const momoPlan = `{"plan":1,"agent":"momo","version":"1.0.0","steps":[{"id":"ask","kind":"approval",` +
	`"approvers":["lead"],"via":{"email":true},"within":"1h"}]}`

// refundPlan is the refund agent's plan a replay runs again: a run of it waits for a person, so its replay rests
// waiting.
const refundPlan = `{"plan":1,"agent":"refund","version":"1.0.0","steps":[{"id":"check","kind":"approval",` +
	`"approvers":["lead"],"via":{"email":true},"within":"1h"}]}`

// snapshotSigner is the Egret document key the faked Egret signs permission snapshots with.
func snapshotSigner(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// heldSnapshot is the Egret connector's state file holding a permission snapshot of the grants signed by signer, as a
// DSSE envelope with the permission-snapshot payload type and freshness inside the signed bytes.
type heldSnapshot struct {
	path   string
	signer *ecdsa.PrivateKey
	grants []string
	mu     sync.Mutex
	signed time.Time
}

// sign writes the snapshot issued a minute before at, living an hour, as Egret issues one.
func (h *heldSnapshot) sign(at time.Time) error {
	signer, err := dsse.NewSigner(licence.DefaultKid, dsse.SchemeECDSAP256SHA256, h.signer)
	if err != nil {
		return err
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9PermissionSnapshot, egret.PermissionSnapshot{
		Environment: "production", Version: "1", Grants: h.grants,
		Freshness: egret.NewFreshness(at.Add(-time.Minute), time.Hour, 1), ContractVersion: egret.ContractVersion,
	})
	if err != nil {
		return err
	}
	h.signed = at
	return egret.NewFileStore(h.path).Save(egret.State{Held: egret.Held{SnapshotToken: string(envelope)}})
}

// refresh signs the snapshot again when the clock has moved half an hour from the last one, as the connector applies
// the snapshot Egret sends on each sync.
func (h *heldSnapshot) refresh(t *testing.T, at time.Time) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if at.Sub(h.signed).Abs() < 30*time.Minute {
		return
	}
	if err := h.sign(at); err != nil {
		t.Error(err)
	}
}

// connectorHolding writes the Egret connector's state holding a permission snapshot of the grants signed by signer at
// noon, and gives it with the settings the guard reads it by, with Egret's document key pinned to trusted.
func connectorHolding(t *testing.T, signer, trusted *ecdsa.PrivateKey, grants ...string) func(string) string {
	t.Helper()
	_, env := connectorKeeping(t, signer, trusted, grants...)
	return env
}

func connectorKeeping(t *testing.T, signer, trusted *ecdsa.PrivateKey, grants ...string) (*heldSnapshot,
	func(string) string,
) {
	t.Helper()
	held := &heldSnapshot{path: filepath.Join(t.TempDir(), "connector.json"), signer: signer, grants: grants}
	if err := held.sign(noonOf()); err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&trusted.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	settings := map[string]string{
		licence.ConnectorState: held.path, licence.DocumentKey: base64.StdEncoding.EncodeToString(der),
	}
	return held, func(name string) string { return settings[name] }
}

// entitledSnapshot gives the guard the settings of a connector holding a verified snapshot that grants Momo, kept
// fresh as the guard's clock moves, as the connector keeps it while it reaches Egret.
func entitledSnapshot(t *testing.T) option {
	t.Helper()
	key := snapshotSigner(t)
	held, env := connectorKeeping(t, key, key, learning.GrantMomo)
	return func(_ *guard, in *phasehwire.Inputs) {
		in.Env = env
		clock := in.Clock
		in.Clock = func() time.Time {
			now := clock()
			held.refresh(t, now)
			return now
		}
	}
}

// running makes the guard's engine over the wired run database and its plans folder, as serve does, and gives the
// mounting serve gives the routes. Only the worker is faked: it answers every output with the answer given.
func (g *guard) running(t *testing.T, answer map[string]any, plans map[string]string) phasehwire.Mounting {
	t.Helper()
	stub := workertest.New()
	stub.On("", workertest.Script{Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
		return wire.OutputResponse{Output: answer}, nil
	}})
	e := engine.New(g.w.Replays(engine.Options{
		Store: g.w.Store, Hub: events.NewHub(), Worker: stub, Logger: slog.New(slog.DiscardHandler), Tools: g.w.Tools,
		Connector: g.w.Caller,
	}))
	t.Cleanup(e.Close)
	folder := fstest.MapFS{}
	for name, text := range plans {
		folder[name+".json"] = &fstest.MapFile{Data: []byte(text)}
	}
	loaded := server.NewPlans(folder, e.Check)
	if err := loaded.Reload(); err != nil {
		t.Fatal(err)
	}
	return phasehwire.Mounting{
		Route:   func(string) (entries.Route, bool) { return entries.Route{}, false },
		Running: phasehwire.Running{Engine: e, Plans: loaded.Lookup},
	}
}

// fakeJira is the Jira edge of the ticket connection: its search finds no issue and its create opens PROJ-7.
type fakeJira struct {
	mu      sync.Mutex
	created []map[string]any
}

func (j *fakeJira) Call(_ context.Context, tool connections.Tool, input any) (any, error) {
	if tool.Name == "searchJiraIssuesUsingJql" {
		return map[string]any{"issues": []any{}}, nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	asked, _ := input.(map[string]any)
	j.created = append(j.created, asked)
	return map[string]any{"key": "PROJ-7", "self": "https://acme.atlassian.net/rest/api/3/issue/7"}, nil
}

func (j *fakeJira) Expresses(connections.Tool) error { return nil }

// onFakeJira makes jira the ticket connection, its two pinned tools compiled and reached through the fake Jira.
func onFakeJira(j *fakeJira) option {
	return func(g *guard, in *phasehwire.Inputs) {
		onJira(g, in)
		in.Live = j
		in.Tools = &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
			jira + "/searchJiraIssuesUsingJql": {Connection: jira, Name: "searchJiraIssuesUsingJql", Access: accessRead},
			jira + "/createJiraIssue":          {Connection: jira, Name: "createJiraIssue", Access: "write"},
		}}
	}
}
