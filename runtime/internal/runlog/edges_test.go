package runlog

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// @obligation AC-28 EF-17
// TestEF17AC28NonceFileThatCannotBeReadOrKeptRefusesTheRead proves a nonce path that is a folder, or sits under a
// file, makes the nonce unkeepable, so the read is refused instead of answered.
func TestEF17AC28NonceFileThatCannotBeReadOrKeptRefusesTheRead(t *testing.T) {
	clock := &moving{at: start}
	if _, err := (&Nonces{Path: t.TempDir(), Now: clock.Now}).Take("a", start); err == nil {
		t.Fatal("want a nonces path that is a folder refused")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Nonces{Path: filepath.Join(file, "n.json"), Now: clock.Now}).Take("a", start); err == nil {
		t.Fatal("want a nonces path under a file refused")
	}
	if fresh, err := (&Nonces{Now: clock.Now}).Take("a", start); !fresh || err != nil {
		t.Fatalf("got %v, %v, want a memory-only nonce taken", fresh, err)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27CleaningKeepsNamesAndSecretsSafeInOddInputs proves an empty name is a placeholder, an empty secret
// withholds nothing, and an answer that cannot be written as JSON is dropped rather than kept raw.
func TestEF16AC27CleaningKeepsNamesAndSecretsSafeInOddInputs(t *testing.T) {
	c := cleaner{environment: TestEnvironment, secrets: []string{"", secretA}}
	if got := c.name(""); got != "step" {
		t.Fatalf("got %q, want the placeholder name", got)
	}
	if got := c.withhold("a "+secretA, Withheld); got != "a "+Withheld {
		t.Fatalf("got %q", got)
	}
	if got := textOf(make(chan int)); got != "" {
		t.Fatalf("got %q, want no text for a value that is not JSON", got)
	}
	if got := trim("a\xffb", 5); got != "ab" {
		t.Fatalf("got %q", got)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27StepsOfEveryEventShape proves a tool result without a service is named by the tool, a result takes its
// content or its value, a run error with no code is run-error, and an empty message is no answer.
func TestEF16AC27StepsOfEveryEventShape(t *testing.T) {
	result := map[string]any{"a": 1}
	tool, _ := stepOf(events.Event{Type: events.TypeToolCallResult, ToolCallName: "lookup", Result: result})
	if tool.Step != "lookup" || tool.Answer == nil {
		t.Fatalf("got %+v", tool)
	}
	failed, _ := stepOf(events.Event{Type: events.TypeRunError})
	if failed.Code != "run-error" || failed.Answer != nil {
		t.Fatalf("got %+v", failed)
	}
	if _, ok := stepOf(events.Event{Type: events.TypeRunStarted}); ok {
		t.Fatal("want no step for another event")
	}
	named, _ := stepOf(events.Event{Type: events.TypeStepFinished, StepName: "plain"})
	if named.Step != "plain" {
		t.Fatalf("got %+v", named)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27RecorderLogsWriteFailuresFollowsOnWakeAndForgetsFinishedRuns proves a step that cannot be written is
// logged and the run still moves on, a wake-up drains the due runs, and a recorder past its follow cap lets go of
// the finished runs only.
func TestEF16AC27RecorderLogsWriteFailuresFollowsOnWakeAndForgetsFinishedRuns(t *testing.T) {
	store, _ := newStore(t)
	stored := fakeEvents{runs: map[string][]events.Event{runOne: {
		{Seq: 1, Type: events.TypeRunError, Timestamp: at(0), Message: "down"},
	}}}
	bad := NewRecorder(writerFor(store, badEnvironment), stored, slog.New(slog.DiscardHandler))
	bad.Notified(runOne)
	bad.Drain()
	if bad.runs[runOne].next != 2 {
		t.Fatalf("got %+v, want the run followed past the failed write", bad.runs[runOne])
	}
	good := NewRecorder(writerFor(store, TestEnvironment), stored, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { good.Run(ctx); close(done) }()
	good.Notified(runOne)
	good.Notified(runOne)
	deadline := time.Now().Add(5 * time.Second)
	for len(readAll(t, store, TestEnvironment).Runs) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if len(readAll(t, store, TestEnvironment).Runs) != 1 {
		t.Fatal("want the woken recorder to write the run")
	}
	crowded := NewRecorder(writerFor(store, TestEnvironment), stored, nil)
	for i := range maxFollowed + 1 {
		crowded.runs[string(rune('a'+i%26))+time.Duration(i).String()] = &follow{finished: i%2 == 0}
	}
	crowded.forget()
	if len(crowded.runs) != (maxFollowed+1)/2 {
		t.Fatalf("got %d runs followed, want the finished ones let go", len(crowded.runs))
	}
}
