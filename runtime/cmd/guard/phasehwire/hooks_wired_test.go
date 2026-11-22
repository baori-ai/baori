package phasehwire_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// onPostgres gives the guard the knowledge driver of the Postgres store, the store of the knowledge-postgres package.
func onPostgres(t *testing.T) option {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	schema := "baori_wired_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	kept, err := postgres.Open(context.Background(), "store", parsed.String(), postgres.DefaultPool())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = kept.Close()
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		_ = admin.Close()
	})
	return func(g *guard, _ *phasehwire.Inputs) { g.know.Driver = kept.Knowledge("knowledge-postgres") }
}

func written(text string) memwire.Body {
	return memwire.Body{Fields: map[string]any{"rule": text}, Envelope: memwire.Envelope{Written: noonOf()}}
}

func policy(text string) kwire.Document {
	passage := kwire.Passage{
		Text: text, Address: "refunds#1", Document: "refunds", Source: kwire.PassageSource{Name: consoleTickets},
	}
	return kwire.Document{
		Set: policies, Source: consoleTickets, Document: "refunds", Version: "1", Passages: []kwire.Passage{passage},
	}
}

func byLina() hooks.Provenance {
	return hooks.Provenance{Origin: hooks.OriginPerson, State: hooks.StateApproved, WrittenBy: approver}
}

func byLesson() hooks.Provenance {
	return hooks.Provenance{
		Origin: hooks.OriginLearned, State: hooks.StateWaiting, Lesson: "L-1", ApprovedBy: approver,
		Evidence: []string{runOne},
	}
}

// seedEntries writes one memory record and one knowledge document a person wrote, then a waiting learned version of
// each, through the guard's hooks layer.
func (g *guard) seedEntries(t *testing.T, key memwire.Key) {
	t.Helper()
	ctx := context.Background()
	first, err := g.w.Layer.Put(ctx, memwire.Put{Key: key, Body: written("ask for the order id")}, byLina())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.w.Layer.Put(ctx, memwire.Put{Key: key, Expected: first.Version, Body: written("WAITING memory")},
		byLesson()); err != nil {
		t.Fatal(err)
	}
	if _, err := g.w.Layer.StoreLearned(ctx, tenant, policy("Refunds need the order id."), byLina()); err != nil {
		t.Fatal(err)
	}
	if _, err := g.w.Layer.StoreLearned(ctx, tenant, policy("WAITING knowledge"), byLesson()); err != nil {
		t.Fatal(err)
	}
}

// agentReads is what an agent's memory get and knowledge search see, through the drivers the engine holds.
func (g *guard) agentReads(t *testing.T, key memwire.Key) string {
	t.Helper()
	ctx := context.Background()
	record, _, err := g.memory.Driver.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	found, err := g.know.Driver.SearchWords(ctx, kwire.Search{Tenant: tenant, Set: policies, Words: "order"})
	if err != nil {
		t.Fatal(err)
	}
	read := []string{}
	if rule, ok := record.Body.Fields["rule"].(string); ok {
		read = append(read, rule)
	}
	for _, passage := range found {
		read = append(read, passage.Text)
	}
	waiting, _ := g.know.Driver.SearchWords(ctx, kwire.Search{Tenant: tenant, Set: policies, Words: "WAITING"})
	for _, passage := range waiting {
		read = append(read, passage.Text)
	}
	return strings.Join(read, " | ")
}

// undo posts an undo of an entry to the learned list's route the guard mounts, as the person the step-up gate in
// front of it signed in.
func (g *guard) undo(t *testing.T, ref hooks.EntryRef) {
	t.Helper()
	answered := g.serve(http.MethodPost, "/api/learning/learned/"+ref.ID()+"/undo", "", phasehwire.Mounting{})
	if answered.Code != http.StatusOK {
		t.Fatalf("the undo of %s answered %d: %s", ref.Entry, answered.Code, answered.Body)
	}
}

// @obligation AC-42
// TestHooksHoldOnEveryDriverOnceWired wires the hooks layer around the run database's memory driver and the
// knowledge driver of the Postgres store (the embedded store's too), has an agent read a waiting entry of each and
// finds both hidden, then undoes each through the learned list's route and finds the previous version back on both
// stores.
func TestHooksHoldOnEveryDriverOnceWired(t *testing.T) {
	for name, postgres := range map[string]bool{"embedded": false, "postgres": true} {
		t.Run(name, func(t *testing.T) {
			options := []option{}
			if postgres {
				options = append(options, onPostgres(t))
			}
			g := wiredGuard(t, options...)
			key := memwire.Key{Tenant: tenant, Memory: "customers", SubjectKind: customer, SubjectDigest: "d1"}
			g.seedEntries(t, key)
			if read := g.agentReads(t, key); strings.Contains(read, "WAITING") {
				t.Fatalf("an agent read %q", read)
			}
			g.undo(t, hooks.MemoryRef(key))
			g.undo(t, hooks.KnowledgeRef(tenant, policy("")))
			read := g.agentReads(t, key)
			if strings.Contains(read, "WAITING") || strings.Count(read, "order id") != 2 {
				t.Fatalf("after the undo an agent read %q", read)
			}
			versions, err := g.w.Versions.List(context.Background(), hooks.KnowledgeRef(tenant, policy("")), 0)
			if err != nil || len(versions) != 3 || versions[0].UndoOf != 1 {
				t.Fatalf("the knowledge versions are %+v (%v)", versions, err)
			}
		})
	}
}
