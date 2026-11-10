package server_test

import (
	"bufio"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
)

func modelText(runID string, sequence int, text string) events.Event {
	return events.Event{Type: events.TypeCustom, Name: events.NameModelText, RunID: runID, Value: map[string]any{
		"step": map[string]any{"id": "draft", "path": "draft", "kind": "ai"}, events.KeyAttemptID: "draft/1",
		events.KeySequence: sequence, events.KeyText: text,
	}}
}

// nextFrame reads the lines of the next frame, its id line included when it has one.
func nextFrame(t *testing.T, scanner *bufio.Scanner) []string {
	t.Helper()
	var lines []string
	for scanner.Scan() {
		if scanner.Text() == "" {
			if len(lines) > 0 {
				return lines
			}
			continue
		}
		lines = append(lines, scanner.Text())
	}
	t.Fatal("the stream ended early")
	return nil
}

func TestFR55StreamedTextGoesLiveWithNoIdAndAJoiningReaderGetsOneCatchUp(t *testing.T) {
	s := newSite(t)
	runID, scanner, closeStream := watchToWaiting(t, s)
	defer closeStream()
	s.hub.Text(runID, modelText(runID, 1, `{"reply":"Thank`))
	frame := nextFrame(t, scanner)
	if len(frame) != 1 || !strings.HasPrefix(frame[0], "data: ") || !strings.Contains(frame[0], `\"reply\":\"Thank`) {
		t.Fatalf("a live model.text is one data line with no id, got %q", frame)
	}
	s.hub.Text(runID, modelText(runID, 2, ` you`))
	_ = nextFrame(t, scanner)
	joined, closeJoined := openStream(t, s, runID, "?from=999")
	defer closeJoined()
	caught := nextEvent(t, joined)
	if caught.Name != events.NameModelText || caught.Value[events.KeyText] != `{"reply":"Thank you` ||
		caught.Value[events.KeySequence] != float64(2) {
		t.Fatalf("a reader joining mid-stream gets the text so far once, got %+v", caught)
	}
	found, _ := s.store.Events(runID, 0)
	for _, event := range found {
		if event.Name == events.NameModelText {
			t.Fatal("the event log keeps no model.text")
		}
	}
}
