package checkback_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// oneStep holds one step result, read and written by its key, and fails as told.
type oneStep struct {
	held      store.StepResult
	read, put error
}

func (o *oneStep) Step(string, string) (store.StepResult, error) { return o.held, o.read }

func (o *oneStep) SaveStep(_, _ string, r store.StepResult) error {
	if o.put == nil {
		o.held = r
	}
	return o.put
}

func keyedOver(steps *oneStep, got wire.CheckResponse, answer error) (checkback.Keyed, *[]wakes.Wake) {
	armed := &[]wakes.Wake{}
	seen := wire.CheckRequest{}
	return checkback.Keyed{
		Checking: checkback.Checking{
			Worker: checker{got: got, seen: &seen},
			Answer: func(tickets.Ref, any) (bool, error) { return false, answer },
			Now:    func() time.Time { return now().Add(6 * time.Minute) },
		},
		Steps: steps, WorkerAt: func(int) (checkback.Checker, bool) { return checker{got: got, seen: &seen}, true },
		Lock: func(string) func() { return func() {} }, Lag: time.Second,
		Arm: func(found ...wakes.Wake) { *armed = append(*armed, found...) },
	}, armed
}

func TestAC32AKeyedReminderArmsOneNextOrAnswersAndToldWhenItsStoreFails(t *testing.T) {
	key := wakes.StepKey{Run: runOne, Path: verifyPath, Attempt: 1}
	steps := &oneStep{held: checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())}
	keyed, armed := keyedOver(steps, wire.CheckResponse{}, nil)
	if err := keyed.Remind(context.Background(), key); err != nil || len(*armed) != 1 || (*armed)[0].Step == nil {
		t.Fatalf("a reminder that found nothing: %v %+v", err, *armed)
	}
	steps.held = checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())
	keyed, armed = keyedOver(steps, wire.CheckResponse{Ready: true, Output: "ok"}, tickets.ErrAnswered)
	if err := keyed.Remind(context.Background(), key); err != nil || len(*armed) != 0 {
		t.Fatalf("a reminder that lost to the ticket: %v %+v", err, *armed)
	}
	steps.held = checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())
	steps.put = errDown
	if err := keyed.Remind(context.Background(), key); !errors.Is(err, errDown) {
		t.Errorf("a reminder that could not keep its step gave %v", err)
	}
	steps.read = errDown
	if err := keyed.Remind(context.Background(), key); !errors.Is(err, errDown) {
		t.Errorf("a reminder that could not read its step gave %v", err)
	}
	steps.read, steps.put = nil, nil
	steps.held = checkback.Mark(parked("ticket:verify#1"), checkback.Owner{Worker: 1}, time.Minute, now())
	keyed.WorkerAt = func(int) (checkback.Checker, bool) { return nil, false }
	if err := keyed.Remind(context.Background(), key); err != nil {
		t.Errorf("a reminder whose worker runs no check gave %v", err)
	}
	steps.read = store.ErrNotFound
	if err := keyed.Remind(context.Background(), key); err != nil {
		t.Errorf("a reminder of a step that is gone gave %v", err)
	}
}
