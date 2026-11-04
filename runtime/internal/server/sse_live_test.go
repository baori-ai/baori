package server_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func nextEvent(t *testing.T, scanner *bufio.Scanner) events.Event {
	t.Helper()
	for scanner.Scan() {
		if data, isData := strings.CutPrefix(scanner.Text(), "data: "); isData {
			var event events.Event
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				t.Fatalf("decoding a frame: %v", err)
			}
			return event
		}
	}
	t.Fatalf("the stream ended early")
	return events.Event{}
}

// watchToWaiting opens the stream from 1 straight after the 202 and reads it live until the run waits.
func watchToWaiting(t *testing.T, s *site) (string, *bufio.Scanner, func()) {
	t.Helper()
	runID := s.startRefund()
	scanner, closeStream := openStream(t, s, runID, "?from=1")
	for {
		event := nextEvent(t, scanner)
		if event.Type == events.TypeStepFinished && event.Status == events.StatusWaiting {
			return runID, scanner, closeStream
		}
	}
}

func readToEnd(t *testing.T, scanner *bufio.Scanner) []events.Event {
	t.Helper()
	found := []events.Event{}
	for {
		event := nextEvent(t, scanner)
		found = append(found, event)
		if event.Type == events.TypeRunFinished {
			return found
		}
	}
}

// @obligation AC-21
func TestAClientFollowsARunLiveThroughTheApprovalToTheEnd(t *testing.T) {
	s := newSite(t)
	runID, scanner, closeStream := watchToWaiting(t, s)
	defer closeStream()
	expect(t, "status at the approval", s.engineStatus(runID), store.RunWaiting)
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	found := readToEnd(t, scanner)
	expect(t, "outcome", found[len(found)-1].Outcome, events.OutcomeCompleted)
}

// @obligation AC-21
func TestAClientSeesADeclineStopTheRun(t *testing.T) {
	s := newSite(t)
	_, scanner, closeStream := watchToWaiting(t, s)
	defer closeStream()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), `{"decision":"declined","by":"sara"}`, http.StatusOK)
	found := readToEnd(t, scanner)
	expect(t, "outcome", found[len(found)-1].Outcome, events.OutcomeStopped)
	declined := false
	for _, event := range found {
		declined = declined || (event.Name == events.NameApprovalAnswered && event.Value["decision"] == "declined")
	}
	expect(t, "saw the decline", declined, true)
	expect(t, "refund sends", len(s.stub.CallsTo(workertest.EndpointExecute, agentName)), 0)
	expect(t, "manual sends", len(s.stub.CallsTo(workertest.EndpointExecute, "refund.manualRefund")), 0)
}
