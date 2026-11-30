package guardsync_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/guardsync"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/worker"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	handbook     = "handbook"
	listChanges  = "sharepoint/list-changes"
	handbookFile = "ask-the-handbook.json"
)

// handbookPlan is a plan whose knowledge step searches the handbook set from one SharePoint library.
const handbookPlan = `{"plan": 1, "agent": "ask-the-handbook", "version": "1.0.0", "steps": [{"id": "answer",
"kind": "sequence", "steps": [{"id": "library", "kind": "knowledge", "set": "handbook", "verb": "search",
"forReads": ["input.question"], "maxKb": 2, "dataClass": "internal", "sources": [{"kind": "connection",
"connection": "sharepoint", "location": "drive-policies"}]}]}]}`

// plansOf loads plan files, by file name, as the guard loads them.
func plansOf(t *testing.T, files map[string]string) *server.Plans {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatalf("writing the plan %s: %v", name, err)
		}
	}
	plans := server.NewPlans(os.DirFS(dir), func(*plan.Plan) error { return nil })
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading the plans: %v", err)
	}
	return plans
}

// runner stands in for the worker: it keeps what it was asked and answers or refuses.
type runner struct {
	asked  []workerwire.ExecuteRequest
	answer any
	err    error
}

func (r *runner) Execute(_ context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
	r.asked = append(r.asked, req)
	return workerwire.ExecuteResponse{Output: r.answer}, r.err
}

// sourceOn is a worker source over the handbook plan whose current worker is at http://new.
func sourceOn(t *testing.T, held *runner, dialled *[]string) *guardsync.WorkerSource {
	t.Helper()
	return &guardsync.WorkerSource{
		Plans: plansOf(t, map[string]string{handbookFile: handbookPlan}),
		Service: &syncs.Service{Workers: func() ([]workerset.Status, error) {
			return []workerset.Status{{Address: "http://old"}, {Generation: 1, Address: "http://new", Current: true}}, nil
		}},
		Dial: func(address string) guardsync.ToolRunner {
			*dialled = append(*dialled, address)
			return held
		},
	}
}

func TestAFakesSourceCallRunsTheToolForTheSetsKnowledgeStepOnTheCurrentWorker(t *testing.T) {
	held, dialled := &runner{answer: map[string]any{"value": []any{}}}, []string{}
	caller := guardsync.SetCaller{Source: sourceOn(t, held, &dialled), Set: handbook}
	got, err := caller.Call(context.Background(), listChanges, map[string]any{"token": "delta-1"})
	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
	if answer, ok := got.(map[string]any); !ok || answer["value"] == nil {
		t.Fatalf("the call gave %#v: want the worker's answer", got)
	}
	if len(dialled) != 1 || dialled[0] != "http://new" || len(held.asked) != 1 {
		t.Fatalf("dialled %v and asked %d times: want the current worker once", dialled, len(held.asked))
	}
	asked := held.asked[0]
	want := workerwire.ExecuteRequest{
		Agent: "ask-the-handbook", Path: "answer.library", Attempt: 1, Context: map[string]any{},
		Input: map[string]any{"tool": listChanges, "input": map[string]any{"token": "delta-1"}},
	}
	if !reflect.DeepEqual(asked, want) {
		t.Fatalf("the worker was asked %+v: want %+v", asked, want)
	}
}

func TestAFakesSourceCallWithNoWorkerOrNoSearchingAgentStopsWithASentence(t *testing.T) {
	ctx := context.Background()
	unbound := guardsync.SetCaller{Source: &guardsync.WorkerSource{}, Set: handbook}
	if _, err := unbound.Call(ctx, listChanges, nil); !errors.Is(err, guardsync.ErrNoWorker) {
		t.Fatalf("a call before the guard is wired gave %v", err)
	}
	source := &guardsync.WorkerSource{
		Plans:   plansOf(t, map[string]string{handbookFile: handbookPlan}),
		Service: &syncs.Service{},
	}
	if _, err := (guardsync.SetCaller{Source: source, Set: "unsearched"}).Call(ctx, listChanges, nil); err == nil ||
		!strings.Contains(err.Error(), "no loaded agent searches the knowledge set unsearched") {
		t.Fatalf("a set no agent searches gave %v", err)
	}
	caller := guardsync.SetCaller{Source: source, Set: handbook}
	if _, err := caller.Call(ctx, listChanges, nil); !errors.Is(err, guardsync.ErrNoWorker) {
		t.Fatalf("a guard with no engine yet gave %v", err)
	}
	source.Service.Workers = func() ([]workerset.Status, error) { return nil, errors.New("the store is down") }
	if _, err := caller.Call(ctx, listChanges, nil); err == nil ||
		!strings.Contains(err.Error(), "could not list its workers: the store is down") {
		t.Fatalf("a failed worker list gave %v", err)
	}
	source.Service.Workers = func() ([]workerset.Status, error) { return []workerset.Status{{Address: "x"}}, nil }
	if _, err := caller.Call(ctx, listChanges, nil); !errors.Is(err, guardsync.ErrNoWorker) {
		t.Fatalf("a guard with no current worker gave %v", err)
	}
}

func TestAFakesSourceCallGivesTheWorkersStatedFailureAsItIs(t *testing.T) {
	refused := &workerwire.CallError{Message: listChanges + " threw: access to the library was withdrawn"}
	held, dialled := &runner{err: refused}, []string{}
	_, err := (guardsync.SetCaller{Source: sourceOn(t, held, &dialled), Set: handbook}).Call(context.Background(),
		listChanges, nil)
	var stated *workerwire.CallError
	if !errors.As(err, &stated) || !strings.Contains(stated.Message, "withdrawn") {
		t.Fatalf("the worker's refusal came back as %v", err)
	}
	if _, ok := guardsync.DialWorker("http://127.0.0.1:1").(*worker.Client); !ok {
		t.Fatal("a fakes sync does not call the worker through the worker client")
	}
}

func TestAFakesSyncFindsTheSetsKnowledgeStepPastAPlanTheGuardRefused(t *testing.T) {
	plans := plansOf(t, map[string]string{
		handbookFile: handbookPlan, "aaa-broken.json": `{"plan": 1, "agent": "aaa-broken"}`,
	})
	found := guardsync.KnowledgeStepOf(plans, handbook)
	if found.Agent != "ask-the-handbook" || found.Path != "answer.library" || found.Step == nil {
		t.Fatalf("found %+v: want the handbook's knowledge step", found)
	}
	if missing := guardsync.KnowledgeStepOf(plans, "unsearched"); missing.Step != nil {
		t.Fatalf("found %+v for a set no plan searches", missing)
	}
}
