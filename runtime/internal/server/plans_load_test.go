package server_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	reloadPath   = "/api/reload"
	runsPath     = "/api/runs"
	agentsPath   = "/api/agents"
	otherPlan    = `{"plan":1,"agent":"other","version":"1.0.0","steps":[{"id":"a","kind":"code"}]}`
	wirteRefusal = `/steps/10/access is \"wirte\", it must be one of \"read\", \"write\"`
	refundIndex  = 10
	refundFile   = "refund.json"
)

func noPlanCheck(*plan.Plan) error { return nil }

func exampleBytes(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/examples/refund/plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	return data
}

// refundWith gives the refund example with its refund step changed.
func refundWith(t *testing.T, change func(step map[string]any)) []byte {
	t.Helper()
	var top map[string]any
	if err := json.Unmarshal(exampleBytes(t), &top); err != nil {
		t.Fatalf("decoding the example: %v", err)
	}
	steps, _ := top["steps"].([]any)
	step, _ := steps[refundIndex].(map[string]any)
	change(step)
	data, err := json.Marshal(top)
	if err != nil {
		t.Fatalf("encoding the example: %v", err)
	}
	return data
}

func mistyped(t *testing.T) []byte {
	t.Helper()
	return refundWith(t, func(step map[string]any) { step["access"] = "wirte" })
}

// expectNoRunStarts holds that the agent answers 422 with the sentence and that no run was recorded.
func (s *site) expectNoRunStarts(sentence string) {
	s.t.Helper()
	answer := s.expectStatus(http.MethodPost, runsPath, ticketBody(), http.StatusUnprocessableEntity)
	if !strings.Contains(answer, sentence) {
		s.t.Errorf("got %s, want it to hold %s", answer, sentence)
	}
	runs, err := s.store.Runs("")
	if err != nil {
		s.t.Fatalf("reading runs: %v", err)
	}
	expect(s.t, "runs", len(runs), 0)
}

func TestAMistypedAccessIsRefusedAtLoad(t *testing.T) {
	t.Run("when the guard starts", func(t *testing.T) {
		plans := server.NewPlans(fstest.MapFS{refundFile: {Data: mistyped(t)}}, noPlanCheck)
		if err := plans.Reload(); err != nil {
			t.Fatalf("reload: %v", err)
		}
		agents := plans.Agents()
		if len(agents) != 1 || agents[0].Agent != agentName || !strings.Contains(agents[0].Refused, `"wirte"`) {
			t.Errorf("got %+v, want refund refused", agents)
		}
		if _, err := plans.Lookup(agentName); !errors.Is(err, plan.ErrInvalid) {
			t.Errorf("got %v, want the refusal", err)
		}
	})
	t.Run("on reload", func(t *testing.T) {
		s := newSite(t)
		s.files[refundFile] = &fstest.MapFile{Data: mistyped(t)}
		reloaded := s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
		if !strings.Contains(reloaded, wirteRefusal) {
			t.Errorf("reload: got %s", reloaded)
		}
		if agents := s.expectStatus(http.MethodGet, agentsPath, "", http.StatusOK); !strings.Contains(agents, wirteRefusal) {
			t.Errorf("agents: got %s", agents)
		}
		s.expectNoRunStarts(wirteRefusal)
	})
}

func TestAMissingRequiredFieldIsRefusedNamingTheParentAndTheField(t *testing.T) {
	s := newSite(t)
	s.files[refundFile] = &fstest.MapFile{Data: refundWith(t, func(step map[string]any) { delete(step, "access") })}
	s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	s.expectNoRunStarts(`/steps/10 is missing the required field \"access\"`)
}

func TestAToolFieldOnACodeStepIsRefused(t *testing.T) {
	s := newSite(t)
	s.files["other.json"] = &fstest.MapFile{
		Data: []byte(`{"plan":1,"agent":"other","version":"1.0.0","steps":[{"id":"a","kind":"code","tool":"x"}]}`),
	}
	answer := s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	if !strings.Contains(answer, `/steps/0/tool is \"x\", it is not allowed`) {
		t.Errorf("got %s", answer)
	}
}

func TestAPlanEditedToARefusedVersionLosesItsGoodVersionUntilItIsFixed(t *testing.T) {
	s := newSite(t)
	s.files["other.json"] = &fstest.MapFile{Data: []byte(otherPlan)}
	s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	good := s.files[refundFile].Data
	s.files[refundFile] = &fstest.MapFile{Data: mistyped(t)}
	s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	s.expectNoRunStarts(wirteRefusal)
	s.expectStatus(http.MethodPost, runsPath, `{"agent":"other","input":{}}`, http.StatusAccepted)
	s.files[refundFile] = &fstest.MapFile{Data: good}
	if reloaded := s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK); strings.Contains(reloaded, "refused") {
		t.Errorf("got %s, want the refusal cleared", reloaded)
	}
	s.startRefund()
}

func TestARunAlreadyStartedFinishesOnThePlanItStartedWith(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	id := s.pendingID()
	s.files[refundFile] = &fstest.MapFile{Data: mistyped(t)}
	s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	s.expectStatus(http.MethodPost, approvePath+id, answerBody, http.StatusOK)
	s.engine.Wait()
	expect(t, "status", s.status(runID), store.RunCompleted)
}

func TestTwoFilesDeclaringOneAgentRefuseItNamingBoth(t *testing.T) {
	s := newSite(t)
	s.files["copy.json"] = &fstest.MapFile{Data: s.files[refundFile].Data}
	answer := s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	if !strings.Contains(answer, "copy.json and refund.json both declare the agent refund") {
		t.Errorf("got %s", answer)
	}
	s.expectNoRunStarts("both declare the agent refund")
}

func TestARefusedFileCannotBeDisplacedByAFileClaimingItsName(t *testing.T) {
	files := fstest.MapFS{refundFile: {Data: []byte(`{"plan":9}`)}, "z.json": {Data: exampleBytes(t)}}
	plans := server.NewPlans(files, noPlanCheck)
	if err := plans.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, err := plans.Lookup(agentName); !errors.Is(err, server.ErrDuplicateAgent) {
		t.Errorf("got %v, want the name refused", err)
	}
}

func TestARefusedFileIsListedUnderItsDeclaredNameOrElseItsFileName(t *testing.T) {
	cases := []struct {
		name string
		file string
		want string
	}{
		{"a declared name", `{"plan":1,"agent":"declared"}`, "declared"},
		{"a name outside the pattern", `{"plan":1,"agent":"Not Good"}`, "notes"},
		{"no agent field", `{"plan":1}`, "notes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plans := server.NewPlans(fstest.MapFS{"notes.json": {Data: []byte(tc.file)}}, noPlanCheck)
			if err := plans.Reload(); err != nil {
				t.Fatalf("reload: %v", err)
			}
			agents := plans.Agents()
			if len(agents) != 1 || agents[0].Agent != tc.want || agents[0].Refused == "" {
				t.Errorf("got %+v, want it refused under %s", agents, tc.want)
			}
		})
	}
}

func TestAWrongPlanVersionKeepsItsOwnSentence(t *testing.T) {
	plans := server.NewPlans(fstest.MapFS{"old.json": {Data: []byte(`{"plan":9,"agent":"old","wat":1}`)}}, noPlanCheck)
	if err := plans.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, err := plans.Lookup("old"); !errors.Is(err, plan.ErrVersion) {
		t.Errorf("got %v, want the version sentence", err)
	}
}

// expectLoads holds one plan to the schema check and the sibling rule.
func expectLoads(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := plan.Validate(data); err != nil {
		t.Errorf("%s: %v", name, err)
	}
	decoded, err := plan.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: decoding: %v", name, err)
	}
	if sentence := plan.SiblingRead(decoded); sentence != "" {
		t.Errorf("%s: %s", name, sentence)
	}
}

func TestASiblingReadInAHandWrittenPlanIsRefusedOnReloadWithTheCompilersSentence(t *testing.T) {
	s := newSite(t)
	s.files["other.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"other","version":"1.0.0","steps":[` +
		`{"id":"lookups","kind":"parallel","steps":[{"id":"order","kind":"code"},` +
		`{"id":"largeRefund","kind":"code","reads":["order.total"]}]}]}`)}
	answer := s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
	const sentence = "LargeRefund reads order inside the lookups group; move it after the group"
	if !strings.Contains(answer, sentence) {
		t.Errorf("got %s, want %s", answer, sentence)
	}
}

func TestASchemaThatDoesNotCompileStopsReloadAndLeavesNoPlanValid(t *testing.T) {
	broken := errors.New("broken schema")
	plans := server.NewPlans(fstest.MapFS{refundFile: {Data: exampleBytes(t)}}, noPlanCheck)
	if err := plans.Reload(); err != nil {
		t.Fatalf("first load: %v", err)
	}
	plans.WithBrokenSchema(broken)
	if err := plans.Reload(); !errors.Is(err, broken) {
		t.Errorf("got %v, want the reload to fail", err)
	}
	if _, err := plans.Lookup(agentName); !errors.Is(err, server.ErrUnknownAgent) {
		t.Errorf("got %v, want no plan left", err)
	}
}

func TestEveryPlanThatMeetsTheLoadCheckPassesItAndTheNamedOnesAreRefused(t *testing.T) {
	compiled, err := filepath.Glob("../engine/testdata/compiled/*.json")
	if err != nil || len(compiled) == 0 {
		t.Fatalf("listing the compiled plans: %v, %v", compiled, err)
	}
	for _, file := range compiled {
		data, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		expectLoads(t, file, data)
	}
	for name, text := range map[string]string{
		agentName: string(exampleBytes(t)), "two approvers": twoApproversPlan, "two writes": twoWritesPlan,
		"drifting": driftingWritePlan, "other": otherPlan,
	} {
		expectLoads(t, name, []byte(text))
	}
	if err := plan.Validate(mistyped(t)); err == nil {
		t.Errorf("the mistyped plan was not refused")
	}
}

func TestWhatASkipClearedIsReadThroughTheRun(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	s.engine.Wait()
	answer := s.expectStatus(http.MethodGet, "/api/runs/"+runID, "", http.StatusOK)
	if !strings.Contains(answer, `"skipped":true`) {
		t.Errorf("got %s, want the skip's record", answer)
	}
}

func TestAPlanFileThatCannotBeReadAsAPlanAnswers422AndNever500(t *testing.T) {
	cases := []struct {
		name string
		file string
		want string
	}{
		{"a truncated file", `{"plan":1,`, "not valid JSON"},
		{"a plan version held as text", `{"plan":"1","agent":"refund"}`, "not valid JSON"},
		{"a value the schema allows and the decoder cannot read", `{"plan":1,"agent":"refund","version":"1.0.0","steps":[` +
			`{"id":"a","kind":"code","timeout":"99999999999999999999d"}]}`, "does not match the contract"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			s.files[refundFile] = &fstest.MapFile{Data: []byte(tc.file)}
			s.expectStatus(http.MethodPost, reloadPath, "", http.StatusOK)
			s.expectNoRunStarts(tc.want)
		})
	}
}
