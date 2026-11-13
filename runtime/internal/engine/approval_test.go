package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	askStep = `{"id":"large","kind":"approval","title":"Approve it","condition":{"reads":["order.total"],` +
		`"label":"when over 100",` +
		`"check":{"read":"input","op":"===","value":"never"}},"approvers":["support-lead"],"count":1,"via":{"email":true},` +
		`"canChange":["amount"],` +
		`"within":"2d","otherwise":{"action":"stop","reason":"no approval"},"binds":"refund"}`
	boundWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","retry":{"tries":2},` +
		`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`
	approverName = "sara@acme.example"
	askPath      = "large"
)

// refundInput maps the write the way the example does: the amount comes from the approval once it has one.
func refundInput(req wire.MapRequest) map[string]any {
	amount := 140.0
	if shown, ok := req.Context[askPath].(map[string]any); ok && shown[amountKey] != nil {
		amount, _ = shown[amountKey].(float64)
	}
	return map[string]any{orderKey: "1042", amountKey: amount}
}

func scriptApproval(b *bench) {
	b.stub.On(askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{
				Input: map[string]any{orderKey: "1042", amountKey: 140.0},
				Reads: []string{orderIDRead, orderTotalRead},
			}, nil
		},
	})
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundInput(req)}, nil
		},
	})
}

func pendingApproval(b *bench) store.Approval {
	b.t.Helper()
	pending, err := b.store.PendingApprovals()
	if err != nil {
		b.t.Fatalf("listing approvals: %v", err)
	}
	if len(pending) != 1 {
		b.t.Fatalf("got %d pending approvals, want 1", len(pending))
	}
	return pending[0]
}

func approveWith(change map[string]any) store.Answer {
	return store.Answer{
		By: approverName, Decision: store.ApprovalApproved, Change: change, Via: "email", Comment: "Fine", Revision: 1,
	}
}

// revisionNow reads the revision a person answering this approval would see, or zero if it is no longer pending.
func (b *bench) revisionNow(id string) int {
	b.t.Helper()
	pending, err := b.store.PendingApprovals()
	if err != nil {
		b.t.Fatalf("listing approvals: %v", err)
	}
	for _, approval := range pending {
		if approval.ID == id {
			return approval.Revision
		}
	}
	return 0
}

// answer gives an answer to the values as they stand, the way a person reading the list would.
func (b *bench) answer(id string, answer store.Answer) {
	b.t.Helper()
	answer.Revision = b.revisionNow(id)
	if _, err := b.engine.Answer(id, answer); err != nil {
		b.t.Fatalf("answering: %v", err)
	}
	b.engine.Wait()
}

// @obligation AC-5
func TestTheRunWaitsAtAnApprovalAndAnAnswerWithAChangeFinishesIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptApproval(b)
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		expect(t, "status while waiting", b.status(runID), store.RunWaiting)
		found := b.events(runID)
		requested := named(found, events.NameApprovalRequested)
		if len(requested) != 1 {
			t.Fatalf("got %d approval.requested, want 1", len(requested))
		}
		value := requested[0].Value
		if value[keyOperationID] == nil || value["digest"] == nil || value["binds"] == nil {
			t.Errorf("got %v, want binds, an operation id and a digest", value)
		}
		expect(t, "step status", finishedStatus(t, found, askPath), events.StatusWaiting)
		messages, _ := b.store.Outbox()
		expect(t, "outbox messages", len(messages), 1)
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "final status", b.status(runID), store.RunCompleted)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":120`) {
			t.Errorf("got %+v, want the write sent with amount 120", calls)
		}
		expect(t, "operation id", any(calls[0].OperationID), value[keyOperationID])
		expectFinishedAnswer(b, runID)
		b.expectValidStream(runID)
	})
}

const keyOperationID = "operationId"

func expectFinishedAnswer(b *bench, runID string) {
	t := b.t
	t.Helper()
	found := b.events(runID)
	answered := named(found, events.NameApprovalAnswered)
	if len(answered) != 1 || answered[0].Value["by"] != approverName || answered[0].Value["needed"] != 1 {
		t.Errorf("got %+v, want approval.answered by the approver", answered)
	}
	expect(t, "approval.bound events", len(named(found, events.NameApprovalBound)), 1)
	output, ok := b.stepResult(runID, askPath).Output.(map[string]any)
	if !ok || output[amountKey] != 120.0 || output["approved"] != true || output["comment"] != "Fine" {
		t.Errorf("got %v, want the approval's output with the change", output)
	}
}

func TestAFalseConditionSkipsTheApprovalAndKeepsTheShownValues(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{amountKey: 140.0}}, nil
			},
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{Result: false}, nil
			},
		})
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{amountKey: 999.0}}, nil
			},
		})
		runID := b.runToRest(planOf(t, askStep, boundWrite), map[string]any{amountKey: 999.0})
		found := b.events(runID)
		expect(t, "approval.skipped events", len(named(found, events.NameApprovalSkipped)), 1)
		expect(t, "step status", finishedStatus(t, found, askPath), events.StatusSkipped)
		output, _ := b.stepResult(runID, askPath).Output.(map[string]any)
		if output["approved"] != true || output["skipped"] != true || output[amountKey] != 140.0 {
			t.Errorf("got %v, want approved, skipped and the shown value", output)
		}
		expect(t, "the write ran under no binding", b.status(runID), store.RunCompleted)
		b.expectValidStream(runID)
	})
}

// @obligation AC-6
func TestTheExecuteTimeCheckRefusesAWriteThatChanged(t *testing.T) {
	cases := []struct {
		name    string
		mapped  map[string]any
		refused bool
	}{
		{"a changed hidden field", map[string]any{orderKey: "9", amountKey: 120.0}, true},
		{"another amount", map[string]any{orderKey: "1042", amountKey: 130.0}, true},
		{"the approved amount", map[string]any{orderKey: "1042", amountKey: 120.0}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runRefusalCase(b, tc.mapped, tc.refused)
			})
		})
	}
}

func runRefusalCase(b *bench, mapped map[string]any, refused bool) {
	t := b.t
	t.Helper()
	scriptApproval(b)
	maps := 0
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			maps++
			if maps == 1 {
				return wire.MapResponse{Input: refundInput(req)}, nil
			}
			return wire.MapResponse{Input: mapped}, nil
		},
	})
	runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
	b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
	sends := len(b.stub.CallsTo(workertest.EndpointExecute, refundPath))
	if !refused {
		expect(t, "sends", sends, 1)
		return
	}
	expect(t, "sends", sends, 0)
	expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
	expect(t, "outcome", b.stepResult(runID, refundPath).Status, store.StepRefused)
	expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	expect(t, "run status", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

// @obligation AC-7
func TestASecondAnswerIsRefusedAndDoesNotResumeTheRunAgain(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptApproval(b)
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		id := pendingApproval(b).ID
		b.answer(id, approveWith(nil))
		before := len(b.events(runID))
		_, err := b.engine.Answer(id, store.Answer{By: "bo", Decision: store.ApprovalApproved, Revision: 1})
		b.engine.Wait()
		if !errors.Is(err, store.ErrAlreadyAnswered) {
			t.Errorf("got %v, want ErrAlreadyAnswered", err)
		}
		expect(t, "events after the late answer", len(b.events(runID)), before)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestADeclineStopsTheRunAndTheWriteNeverRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptApproval(b)
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		b.answer(pendingApproval(b).ID, store.Answer{By: approverName, Decision: store.ApprovalDeclined})
		expect(t, "status", b.status(runID), store.RunStopped)
		found := b.events(runID)
		last := lastEvent(t, found)
		expect(t, "outcome", last.Outcome, events.OutcomeStopped)
		expect(t, "stopped by", last.StoppedBy.Path, askPath)
		answered := named(found, events.NameApprovalAnswered)
		if len(answered) != 1 || answered[0].Value["decision"] != store.ApprovalDeclined {
			t.Errorf("got %+v, want approval.answered declined", answered)
		}
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		b.expectValidStream(runID)
	})
}

func TestADeclineWithAnAlertTellsTheChannel(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},` +
			`"otherwise":{"action":"alert","via":{"slack":"#s"}}}`
		b.runToRest(planOf(t, step), nil)
		b.answer(pendingApproval(b).ID, store.Answer{By: approverName, Decision: store.ApprovalDeclined})
		messages, _ := b.store.Outbox()
		expect(t, "outbox messages", len(messages), 2)
		expect(t, "alert channel", messages[1].To, "#s")
	})
}
