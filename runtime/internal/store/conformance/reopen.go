package conformance

import (
	"reflect"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func reopened(t suite.T, h Harness) {
	t.Helper()
	t.Run("17 AC-1 a durable store keeps every kind across a close and a reopen", func(t suite.T) {
		durable(t, h)
		keepsEverything(t, h)
	})
}

// everything writes one record of every kind.
func everything(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	must(t, s.SaveStep("r1", "a", store.StepResult{Status: stepDone, Output: "out"}))
	if _, err := s.AppendEvent("r1", eventOf(events.TypeRunStarted)); err != nil {
		t.Fatalf("append: %v", err)
	}
	must(t, s.CreateOperation(store.Operation{ID: opID, RunID: "r1", Path: sendPath, Status: store.OpSent}))
	if _, err := s.ClaimUnique(agentName, []string{orderID}, opID); err != nil {
		t.Fatalf("claim: %v", err)
	}
	must(t, s.CreateApproval(approvalOf(approvalID, "r1")))
	must(t, s.SaveCard(store.Card{ApprovalID: approvalID, Connection: "slack", Ref: "m", Revision: 1, State: "open"}))
	must(t, s.SaveOutbox(store.Message{RunID: "r1", Channel: "email", Text: "hi", Created: noon()}))
	must(t, s.SaveRepeat(store.Repeat{Scope: "k", Key: "i", RunID: "r1", Expires: noon().AddDate(1, 0, 0)}))
	must(t, s.TagSubject("r1", "customer:d1"))
}

type snapshot struct {
	Run       store.Run
	Steps     []store.StepResult
	Events    []store.Event
	Unsettled []store.Operation
	Pending   []store.Approval
	Cards     []store.Card
	Outbox    []store.Message
	About     []store.Run
	Repeat    store.Repeat
	Claimed   bool
}

func snapshotOf(t suite.T, s store.Store) snapshot {
	t.Helper()
	var got snapshot
	var err error
	got.Run, got.Steps, err = s.LoadRun("r1")
	must(t, err)
	got.Events, err = s.Events("r1", 0)
	must(t, err)
	got.Unsettled, err = s.Unresolved("r1")
	must(t, err)
	got.Pending, err = s.PendingApprovals()
	must(t, err)
	got.Cards, err = s.Cards(approvalID)
	must(t, err)
	got.Outbox, err = s.Outbox()
	must(t, err)
	got.About, err = s.RunsAbout("customer:d1")
	must(t, err)
	got.Repeat, _, err = s.Repeat("k", "i", noon())
	must(t, err)
	got.Claimed, err = s.ClaimUnique(agentName, []string{orderID}, "op_2")
	must(t, err)
	return got
}

func keepsEverything(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	everything(t, s)
	before := snapshotOf(t, s)
	again := h.Reopen(t.Testing(), s)
	t.Cleanup(func() { _ = again.Close() })
	if after := snapshotOf(t, again); !reflect.DeepEqual(before, after) {
		t.Fatalf("after a reopen the store holds %+v, before it held %+v", after, before)
	}
}
