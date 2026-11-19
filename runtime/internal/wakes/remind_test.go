package wakes_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// reminder is a sweeper that also runs a reminder by its step key.
type reminder struct {
	sweeper
	keys  []wakes.StepKey
	fails error
}

func (r *reminder) Remind(key wakes.StepKey) error {
	r.keys = append(r.keys, key)
	return r.fails
}

func TestAC32ACheckBackWakeRunsItsReminderByKeyAndSweepsNothing(t *testing.T) {
	r := newRig()
	held := &reminder{}
	h := r.handler()
	h.Sweep = held
	wake := wakes.ForCheckBack("run_1", "verify", 2, slot())
	if outcome, err := h.Handle(context.Background(), wake); outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("the reminder gave %s %v", outcome, err)
	}
	if len(held.keys) != 1 || *wake.Step != held.keys[0] || held.swept != 0 {
		t.Errorf("reminded %+v and swept %d", held.keys, held.swept)
	}
	held.fails = errBroken
	if outcome, err := h.Handle(context.Background(), wake); outcome != wakes.OutcomeFailed || err == nil {
		t.Errorf("a failed reminder gave %s %v", outcome, err)
	}
}
