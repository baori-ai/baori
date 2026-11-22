package phasehwire_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// TestTheSettingsAreReadFromTheCompiledFiles reads the defaults when nothing is declared, the declared values when
// the files are there, and stops on a file that does not read.
func TestTheSettingsAreReadFromTheCompiledFiles(t *testing.T) {
	dir := t.TempDir()
	learned, brained, err := phasehwire.ReadSettings(dir)
	if err != nil || learned.FleetTop != phasehwire.DefaultLearning().FleetTop || len(brained.Kinds) != 0 {
		t.Fatalf("with nothing declared: %+v %+v %v", learned, brained, err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(phasehwire.LearningFile, `{"format":1,"fleetTop":3}`)
	write(phasehwire.BrainFile, `{"format":1,"kinds":{"customer":{"group":"customers","states":["new"]}}}`)
	if learned, brained, err = phasehwire.ReadSettings(dir); err != nil || learned.FleetTop != 3 ||
		len(brained.Kinds) != 1 {
		t.Fatalf("with both declared: %+v %+v %v", learned, brained, err)
	}
	write(phasehwire.BrainFile, `{`)
	if _, _, err := phasehwire.ReadSettings(dir); err == nil || !strings.Contains(err.Error(), "run baori build") {
		t.Fatalf("a broken file gave %v", err)
	}
}

// TestTheGuardFindsItsTablesAndWebhooks finds the version 14 tables of a durable store and none elsewhere, refuses
// phase H without them, and finds the webhook route a connection signs for.
func TestTheGuardFindsItsTablesAndWebhooks(t *testing.T) {
	if phasehwire.TablesOf(openStore(t)) == nil || phasehwire.TablesOf("memory") != nil {
		t.Fatal("the tables were not told apart")
	}
	if _, err := phasehwire.Wire(phasehwire.Inputs{}); !errors.Is(err, phasehwire.ErrNoTables) {
		t.Fatalf("wiring with no tables gave %v", err)
	}
	table := &entries.Table{Routes: []entries.Route{
		{Kind: entries.KindWebhook, Address: "/hooks/jira", Signing: &entries.Signing{Connection: jira}},
		{Kind: entries.KindWebhook, Address: "/hooks/open"},
	}}
	find := phasehwire.WebhookOf(func() *entries.Table { return table })
	if route, found := find(jira); !found || route.Address != "/hooks/jira" {
		t.Fatalf("jira's webhook is %+v %v", route, found)
	}
	if _, found := find("slack"); found {
		t.Fatal("a connection with no webhook found one")
	}
}

// live is a live connector that answers every tool and expresses only the tools of one connection.
type live struct{ connection string }

func (l live) Call(_ context.Context, tool connections.Tool, _ any) (any, error) {
	return map[string]any{"called": tool.Connection + "/" + tool.Name}, nil
}

func (l live) Expresses(tool connections.Tool) error {
	if tool.Connection != l.connection {
		return errors.New("not expressed")
	}
	return nil
}

// TestTheRouterSendsEachCallWhereItBelongs sends a baori call to the registry and every other call to the live
// connector, refusing one when there is none, and asks the live connector what it expresses.
func TestTheRouterSendsEachCallWhereItBelongs(t *testing.T) {
	g := wiredGuard(t)
	router := phasehwire.Router{Builtin: g.w.Registry, Live: live{connection: jira}}
	jiraTool := connections.Tool{Connection: jira, Name: "createJiraIssue", Source: "mcp"}
	if answer, err := router.Call(context.Background(), jiraTool, nil); err != nil ||
		answer.(map[string]any)["called"] != "jira/createJiraIssue" {
		t.Fatalf("a jira call gave %v %v", answer, err)
	}
	if _, err := (phasehwire.Router{Builtin: g.w.Registry}).Call(context.Background(), jiraTool, nil); !errors.Is(err,
		phasehwire.ErrNoConnector) {
		t.Fatalf("a call with no live connector gave %v", err)
	}
	builtIn := toolOf(t, g.w.Tools, "picture.measures")
	if router.Expresses(builtIn) != nil || router.Expresses(jiraTool) != nil ||
		router.Expresses(connections.Tool{Connection: "slack"}) == nil {
		t.Fatal("the router did not say what is expressed")
	}
	if (phasehwire.Router{Builtin: g.w.Registry}).Expresses(jiraTool) == nil {
		t.Fatal("a router with no live connector expressed a connector tool")
	}
	if phasehwire.GrantName("lessons.apply") != builtin.Connection+"/lessons-apply" {
		t.Fatalf("the grant name is %s", phasehwire.GrantName("lessons.apply"))
	}
}

// TestTheVaultDerivesAndKeepsNothing refuses a key with no memory key and keeps nothing.
func TestTheVaultDerivesAndKeepsNothing(t *testing.T) {
	if _, _, err := (phasehwire.DerivedVault{}).Sealed(context.Background(), tenant); err == nil {
		t.Fatal("a vault with no memory key gave a key")
	}
	if err := (phasehwire.DerivedVault{}).Keep(context.Background(), tenant, "sealed"); err != nil {
		t.Fatal(err)
	}
}

// TestTheDefaultsFailClosed wires a guard with no replay, no snapshot, no limits and no ticket connection: a replay
// fails, Momo is not ready, and a guard with no memory or knowledge store still wires.
func TestTheDefaultsFailClosed(t *testing.T) {
	g := wiredGuard(t)
	g.startMomo(t)
	id := g.propose(t, "knowledge", "data", orderID, policies)
	kept := learning.Case{
		Agent: refund, Run: runOne, Sort: learning.SortExposing, Input: json.RawMessage(`{}`),
		Answers: json.RawMessage(`[]`), Output: json.RawMessage(`{}`),
	}
	if err := g.cases().Keep(context.Background(), tenant, kept); err != nil {
		t.Fatal(err)
	}
	if replayed := g.call(agentMomo, "lessons.replay", accessRead, map[string]any{keyLesson: id}); replayed.err == nil {
		t.Fatalf("a replay with no runner gave %v", replayed.output)
	}
	if ready := g.call(agentMomo, "momo.ready", accessRead, map[string]any{}); ready.err != nil ||
		strings.Contains(string(jsonOf(t, ready.output)), `"run":true`) {
		t.Fatalf("with no snapshot Momo was %s (%v)", jsonOf(t, ready.output), ready.err)
	}
	st := openStore(t)
	if _, err := phasehwire.Wire(phasehwire.Inputs{Tables: st, Store: st}); err != nil {
		t.Fatalf("wiring with no memory or knowledge store gave %v", err)
	}
}

// TestAProposalWhoseApprovalCannotOpenFails fails a proposal whose approval the inbox cannot keep.
func TestAProposalWhoseApprovalCannotOpenFails(t *testing.T) {
	g := wiredGuard(t)
	g.startMomo(t)
	g.drop(t, "approvals")
	proposed := g.call(agentMomo, "lessons.propose", "write", lessonInput("knowledge", "data", orderID, policies))
	if proposed.err == nil {
		t.Fatalf("a proposal with no inbox opened %v", proposed.output)
	}
}

// TestTheLimitsAndTheTicketConnectionAreTheGuards gives apply the live limits of an agent and a ticket connection on
// a live connector: a lesson that widens the live agent is refused at apply.
func TestTheLimitsAndTheTicketConnectionAreTheGuards(t *testing.T) {
	limited := func(_ *guard, in *phasehwire.Inputs) {
		in.Limits = func(context.Context, string, string) (apply.Limits, error) { return apply.Limits{}, nil }
		in.Live = live{connection: jira}
		onJira(nil, in)
	}
	for _, g := range []*guard{wiredGuard(t, withApprovers(t), limited), wiredGuard(t, withApprovers(t))} {
		g.startMomo(t)
		id := g.propose(t, "setup", "ticket", "Use the stripe connection for refunds.", "permission:stripe:read")
		g.approve(t, id)
		g.settle(t, id)
		applied := g.apply(id)
		if applied.err != nil || !strings.Contains(string(jsonOf(t, applied.output)), apply.ReasonWidens) {
			t.Fatalf("a widening lesson gave %s (%v)", jsonOf(t, applied.output), applied.err)
		}
	}
}

// TestThePartsShowWhatTheyHold shows Ana's kept case and picture thing through subject:show, never a value.
func TestThePartsShowWhatTheyHold(t *testing.T) {
	g := wiredGuard(t)
	g.seedAna(t)
	service := &subjects.Service{Store: g.store, Memory: g.memory, Knowledge: g.know, Parts: g.w.Parts}
	shown, err := service.Show(context.Background(), subjects.Asked{Kind: customer, ID: ana})
	if err != nil || len(shown.Parts[phasehwire.CasesPart]) != 1 || len(shown.Parts[phasehwire.PicturePart]) != 1 {
		t.Fatalf("subject:show gave %+v (%v)", shown.Parts, err)
	}
	if strings.Contains(string(jsonOf(t, shown.Parts)), ana) {
		t.Fatalf("subject:show showed a value: %s", jsonOf(t, shown.Parts))
	}
}

// TestMomoIsNotReadyWhenItsSwitchesCannotBeRead fails momo.ready, not answering ready, when the switches cannot be
// read.
func TestMomoIsNotReadyWhenItsSwitchesCannotBeRead(t *testing.T) {
	g := wiredGuard(t, entitledSnapshot(t))
	g.drop(t, "learning_switches")
	if ready := g.call(agentMomo, "momo.ready", accessRead, map[string]any{}); ready.err == nil {
		t.Fatalf("momo.ready with no switches gave %s", jsonOf(t, ready.output))
	}
}
