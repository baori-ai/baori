package wakes_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// cleanup counts the run folder cleanups the daily sweep ran, and fails when told.
type cleanup struct {
	ran   int
	fails error
}

func (c *cleanup) Run(context.Context) ([]string, error) {
	c.ran++
	return nil, c.fails
}

func TestAC10TheDailySweepRunsTheRunFolderCleanupAndNamesItsFailure(t *testing.T) {
	r := newRig()
	daily, _ := wakes.Daily()
	daily.At = slot()
	folders := &cleanup{}
	h := r.handler()
	h.Folders = folders
	if outcome, err := h.Handle(context.Background(), daily); outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("got %s and %v", outcome, err)
	}
	folders.fails = errBroken
	outcome, err := h.Handle(context.Background(), daily)
	if outcome != wakes.OutcomeFailed || err == nil || !strings.Contains(err.Error(), "run folder cleanup") {
		t.Fatalf("got %s and %v", outcome, err)
	}
	if folders.ran != 2 {
		t.Errorf("the cleanup ran %d times", folders.ran)
	}
}
