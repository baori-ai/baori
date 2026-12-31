package replay

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Parked is what a person needs to know to settle an unknown write.
type Parked struct {
	RunID       string   `json:"runId"`
	Step        string   `json:"step"`
	Tool        string   `json:"tool"`
	OperationID string   `json:"operationId"`
	Key         []string `json:"key,omitempty"`
	Unknown     string   `json:"unknown"`
	Needs       []string `json:"needs,omitempty"`
}

// ParkedRecords is what AllParked reads of the store.
type ParkedRecords interface {
	Records
	Runs(status string) ([]store.Run, error)
}

// AllParked lists the unknown writes of every parked run, each with the fields needs says a person supplies.
func AllParked(s ParkedRecords, needs func(runID, path string) []string) ([]Parked, error) {
	runs, err := s.Runs(store.RunParked)
	if err != nil {
		return nil, fmt.Errorf("listing parked runs: %w", err)
	}
	parked := []Parked{}
	for _, run := range runs {
		ops, err := Unsettled(s, run.ID)
		if err != nil {
			return nil, err
		}
		for _, op := range ops {
			parked = append(parked, Parked{
				RunID: run.ID, Step: op.Path, Tool: op.Tool, OperationID: op.ID, Key: op.Key, Unknown: Unknown(op),
				Needs: needs(run.ID, op.Path),
			})
		}
	}
	return parked, nil
}

// Settle records a person's word on an unsettled write, with what they say the write answered in the same update. A
// write already saved done stays done when they say it did not happen, so it can never be sent again.
func Settle(s store.Store, op store.Operation, happened bool, output any) error {
	switch {
	case happened:
		return s.UpdateOperation(op.ID, Outcome(context.Background(), store.StepResult{Output: output}))
	case op.Status == store.OpDone:
		return nil
	}
	return s.UpdateOperation(op.ID, store.Outcome{Status: store.OpFailed})
}

// Prior finds, among a run's unresolved operations, the one a write that runs again sent and got no answer for. Inside
// a loop it is the item's own action id. Elsewhere it is the one unresolved operation at the write's path, which an
// older guard may have given another id: the write takes that id over, so a run resumed after a crash sends again only
// under it, inside the provider's retention, or parks for a person: never under a new id (P3-05).
func Prior(unresolved []store.Operation, id, path string) *store.Operation {
	inside := loop.Inside(path)
	for _, op := range unresolved {
		if op.ID == id || (!inside && op.Path == path) {
			return &op
		}
	}
	return nil
}

// Unanswered is why a write that was sent parks its run, and the result it is parked with.
func Unanswered(s *plan.Step, attempt int) (string, store.StepResult) {
	return "the guard does not know whether " + s.Tool + " took effect", store.StepResult{
		Status: events.StatusParked, Attempt: attempt, NoFallback: true,
		Error: "the write was sent and no answer came back, a person must say whether it happened",
	}
}

// NotKept is why a write that is done and kept no answer parks its run, and the result it is parked with. It is never
// sent again: a person says what it answered.
func NotKept(op store.Operation) (string, store.StepResult) {
	return "the guard does not know " + Unknown(op), store.StepResult{
		Status: events.StatusParked, Attempt: op.Attempt, NoFallback: true,
		Error: "the write was done and its answer was not kept, a person must say what it answered",
	}
}
