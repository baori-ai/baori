package engine_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

var errBroken = errors.New("the store is broken")

// brokenStore fails the named calls; the store is a boundary, so a test may mock it.
type brokenStore struct {
	store.Store
	createRun error
	update    error
	save      error
	append    error
	runs      error
	unknown   error
	claim     error
	createOp  error
	updateOp  error
	approval  error
	outbox    error
}

func (s *brokenStore) CreateRun(run store.Run) error {
	if s.createRun != nil {
		return s.createRun
	}
	return s.Store.CreateRun(run)
}

func (s *brokenStore) UpdateRun(run store.Run) error {
	if s.update != nil {
		return s.update
	}
	return s.Store.UpdateRun(run)
}

func (s *brokenStore) SaveStep(runID, path string, r store.StepResult) error {
	if s.save != nil {
		return s.save
	}
	return s.Store.SaveStep(runID, path, r)
}

func (s *brokenStore) AppendEvent(runID string, e store.Event) (int, error) {
	if s.append != nil {
		return 0, s.append
	}
	return s.Store.AppendEvent(runID, e)
}

func (s *brokenStore) Runs(status string) ([]store.Run, error) {
	if s.runs != nil {
		return nil, s.runs
	}
	return s.Store.Runs(status)
}

func (s *brokenStore) Unresolved(runID string) ([]store.Operation, error) {
	if s.unknown != nil {
		return nil, s.unknown
	}
	return s.Store.Unresolved(runID)
}

func (s *brokenStore) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	if s.claim != nil {
		return false, s.claim
	}
	return s.Store.ClaimUnique(tool, key, opID)
}

func (s *brokenStore) CreateOperation(op store.Operation) error {
	if s.createOp != nil {
		return s.createOp
	}
	return s.Store.CreateOperation(op)
}

func (s *brokenStore) UpdateOperation(id string, outcome store.Outcome) error {
	if s.updateOp != nil {
		return s.updateOp
	}
	return s.Store.UpdateOperation(id, outcome)
}

func (s *brokenStore) CreateApproval(approval store.Approval) error {
	if s.approval != nil {
		return s.approval
	}
	return s.Store.CreateApproval(approval)
}

func (s *brokenStore) SaveOutbox(message store.Message) error {
	if s.outbox != nil {
		return s.outbox
	}
	return s.Store.SaveOutbox(message)
}

func (b *bench) engineOver(s store.Store) *engine.Engine {
	return engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     s, Worker: b.stub, Hub: b.hub, IDs: b.ids, Clock: instantClock{},
		Logger: discardLogger(),
	})
}

func TestAStoreThatStopsWorkingEndsTheRunWithAnError(t *testing.T) {
	cases := []struct {
		name    string
		breakIt func(*brokenStore)
	}{
		{"saving a step", func(s *brokenStore) { s.save = errBroken }},
		{"updating the run", func(s *brokenStore) { s.update = errBroken }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				broken := &brokenStore{Store: b.store}
				tc.breakIt(broken)
				e := b.engineOver(broken)
				defer e.Close()
				runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, codeA, codeB)})
				if err != nil {
					b.t.Fatalf("start: %v", err)
				}
				e.Wait()
				last := lastEvent(b.t, b.events(runID))
				expect(b.t, "type", last.Type, events.TypeRunError)
				expect(b.t, "code", last.Code, "store_failed")
			})
		})
	}
}

func TestStartReportsAnEventThatCannotBeRecorded(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.engineOver(&brokenStore{Store: b.store, append: errBroken})
		defer e.Close()
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, codeA)}); !errors.Is(err, errBroken) {
			b.t.Errorf("got %v, want the store's error", err)
		}
	})
}

func TestAWriteTheStoreCannotRecordIsRefusedAndNeverSent(t *testing.T) {
	cases := []struct {
		name    string
		breakIt func(*brokenStore)
	}{
		{"recording the operation", func(s *brokenStore) { s.createOp = errBroken }},
		{"claiming the key", func(s *brokenStore) { s.claim = errBroken }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				broken := &brokenStore{Store: b.store}
				tc.breakIt(broken)
				e := b.engineOver(broken)
				defer e.Close()
				b.stub.On("order", outputs(map[string]any{"id": "1042"}))
				runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, parkingStep, parkingWrite)})
				if err != nil {
					b.t.Fatalf("start: %v", err)
				}
				e.Wait()
				expect(b.t, "outcome", b.stepResult(runID, refundPath).Status, store.StepRefused)
			})
		})
	}
}

func TestListingFailuresAreReported(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.engineOver(&brokenStore{Store: b.store, runs: errBroken})
		defer e.Close()
		if _, err := e.Parked(); !errors.Is(err, errBroken) {
			t.Errorf("parked: got %v", err)
		}
		if _, err := e.Deliver(engine.Delivery{Event: "x"}); !errors.Is(err, errBroken) {
			t.Errorf("deliver: got %v", err)
		}
	})
}

func TestParkedAndSettleReportAStoreFailure(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := parkARun(b)
		operation := parkedOperation(b)
		e := b.engineOver(&brokenStore{Store: b.store, unknown: errBroken})
		defer e.Close()
		if _, err := e.Parked(); !errors.Is(err, errBroken) {
			t.Errorf("parked: got %v", err)
		}
		if _, err := e.Settle(runID, engine.Settlement{OperationID: operation, Happened: true}); !errors.Is(err, errBroken) {
			t.Errorf("settle: got %v", err)
		}
		updating := b.engineOver(&brokenStore{Store: b.store, updateOp: errBroken})
		defer updating.Close()
		settled := engine.Settlement{OperationID: operation, Happened: true}
		if _, err := updating.Settle(runID, settled); err != nil {
			t.Errorf("a settlement saved on its step gave %v", err)
		}
		updating.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends", b.sends(refundPath), 1)
	})
}

func TestAnApprovalTheStoreCannotRecordFailsTheStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.engineOver(&brokenStore{Store: b.store, approval: errBroken})
		defer e.Close()
		step := `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true}}`
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, step)})
		if err != nil {
			b.t.Fatalf("start: %v", err)
		}
		e.Wait()
		expect(b.t, "status", b.stepResult(runID, askPath).Status, events.StatusFailed)
	})
}

func TestAWriteWhoseOperationCannotBeUpdatedEndsTheRunWithAnError(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.engineOver(&brokenStore{Store: b.store, updateOp: errBroken})
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, refundNoIdempotency)})
		if err != nil {
			b.t.Fatalf("start: %v", err)
		}
		e.Wait()
		expect(b.t, "code", lastEvent(b.t, b.events(runID)).Code, "store_failed")
		expect(b.t, "sends", b.sends(refundPath), 0)
	})
}

func TestAnOutboxThatFailsIsReported(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.engineOver(&brokenStore{Store: b.store, outbox: errBroken})
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, notifyStep)})
		if err != nil {
			b.t.Fatalf("start: %v", err)
		}
		e.Wait()
		expect(b.t, "code", lastEvent(b.t, b.events(runID)).Code, "store_failed")
	})
}

func TestAStoreFailureMidGroupEndsTheRunWithoutFinishingTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		broken := &brokenStore{Store: b.store}
		e := b.engineOver(broken)
		defer e.Close()
		broken.save = errBroken
		group := `{"id":"g","kind":"sequence","steps":[` + codeA + `,` + codeB + `]}`
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, group)})
		if err != nil {
			b.t.Fatalf("start: %v", err)
		}
		e.Wait()
		expect(b.t, "code", lastEvent(b.t, b.events(runID)).Code, "store_failed")
	})
}
