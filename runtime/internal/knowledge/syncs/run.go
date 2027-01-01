package syncs

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// AgentPrefix names a sync's run and its own line in the month spend table: knowledge:<set> (section 8.5).
const AgentPrefix = "knowledge:"

// modeSync is the mode a sync run is recorded with.
const modeSync = "sync"

// DocumentsStep is the one step of a sync run: a for each loop over the set's documents.
const DocumentsStep = "documents"

// AgentOf is the agent a sync of the set runs as, and the name of its budget line.
func AgentOf(set string) string {
	return AgentPrefix + set
}

// SyncPlan is the built-in plan of a sync run: one for each step over the set's documents and no worker, so the
// living view draws its loop and its budget line as any run's.
func SyncPlan(set string) *plan.Plan {
	return &plan.Plan{
		Plan: 1, Agent: AgentOf(set), Version: "1.0.0",
		Steps: []plan.Step{{
			ID: DocumentsStep, Kind: plan.KindEach, Title: "For each document of " + set,
		}},
	}
}

// begin records the sync's run as running, or gives no run when the guard keeps no run store.
func (s *Service) begin(name, trigger string) (store.Run, error) {
	if s.Runs == nil {
		return store.Run{}, nil
	}
	random := make([]byte, 12)
	_, _ = rand.Read(random)
	encoded, err := json.Marshal(SyncPlan(name))
	if err != nil {
		return store.Run{}, err
	}
	run := store.Run{
		ID: "run_" + hex.EncodeToString(random), Agent: AgentOf(name), Mode: modeSync, Status: store.RunRunning,
		Plan: encoded, Created: s.now(), Actor: events.Actor{Kind: "system", Name: trigger}, Entry: trigger,
		KnowledgeStore: s.Driver.Declare().Driver,
	}
	s.track(name, run.ID)
	if err := s.Runs.CreateRun(run); err != nil {
		s.forget(run)
		return store.Run{}, fmt.Errorf("recording the sync run of %s: %w", name, err)
	}
	return run, nil
}

// track names the run a sync of the set runs as, so a second start says which one.
func (s *Service) track(name, runID string) {
	s.mu.Lock()
	if s.runIDs == nil {
		s.runIDs = map[string]string{}
	}
	s.runIDs[name] = runID
	s.mu.Unlock()
}

// end records where the sync run got to: the documents step with its counts and cost, and the run completed, or
// failed with the sentence, so a sync fails visibly.
func (s *Service) end(run store.Run, applied knowledge.Applied, failure error) {
	if run.ID == "" {
		return
	}
	defer s.forget(run)
	status, sentence := store.RunCompleted, ""
	if failure != nil {
		status, sentence = store.RunFailed, failure.Error()
	}
	counts := map[string]any{
		"documents": applied.Documents, "passages": applied.Passages, "embedded": applied.Embedded,
		"waiting": applied.Waiting, "outcome": applied.Outcome,
	}
	_ = s.Runs.SaveStep(run.ID, DocumentsStep, store.StepResult{
		Path: DocumentsStep, Status: stepStatus(failure), Attempt: 1, Output: counts, Cost: applied.Cost,
		Error: sentence, Started: run.Created,
	})
	run.Status, run.Reason, run.Result = status, sentence, counts
	_ = s.Runs.UpdateRun(run)
}

// forget is track undone, unless another run of the set is at work by now.
func (s *Service) forget(run store.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name := nameOf(run.Agent); s.runIDs[name] == run.ID {
		delete(s.runIDs, name)
	}
}

func stepStatus(failure error) string {
	if failure != nil {
		return "failed"
	}
	return "done"
}

func nameOf(agent string) string {
	return agent[len(AgentPrefix):]
}

// runningSentence names the run a sync of the set already runs as, so a second start says which one.
func (s *Service) runningSentence(name string) string {
	if id := s.runIDs[name]; id != "" {
		return fmt.Sprintf("%s: a sync of it is already running as run %s", name, id)
	}
	return name
}
