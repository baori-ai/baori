package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// previousRun is the run document as the release before B4 reads and writes it: it has no deadline.
type previousRun struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func TestAC21ARunWithADeadlineIsReadAndWrittenByThePreviousRelease(t *testing.T) {
	at := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	doc, err := json.Marshal(store.Run{ID: "run_1", Status: store.RunWaiting, Deadline: at})
	if err != nil {
		t.Fatal(err)
	}
	var kept store.Run
	if err := json.Unmarshal(doc, &kept); err != nil || !kept.Deadline.Equal(at) {
		t.Errorf("the deadline read back as %v, %v", kept.Deadline, err)
	}
	var old previousRun
	if err := json.Unmarshal(doc, &old); err != nil || old.ID != "run_1" {
		t.Fatalf("the previous release read %+v, %v", old, err)
	}
	written, _ := json.Marshal(old)
	var back store.Run
	if err := json.Unmarshal(written, &back); err != nil || !back.Deadline.IsZero() {
		t.Errorf("a run written before B4 read back as %+v, %v", back, err)
	}
	if bare, _ := json.Marshal(store.Run{ID: "run_2"}); contains(bare, "deadline") {
		t.Errorf("a run with no deadline wrote one: %s", bare)
	}
}

func contains(doc []byte, key string) bool {
	var fields map[string]any
	_ = json.Unmarshal(doc, &fields)
	_, found := fields[key]
	return found
}
