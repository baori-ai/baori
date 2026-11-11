package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func TestAC18AnOutputItsSchemaRefusesFailsTheRunAndIsNeverServedOrStored(t *testing.T) {
	s := newSite(t)
	s.stub.On("", workertestOutput(refundOutput("hostile-value")))
	runID := s.startRefund()
	s.engine.Wait()
	s.do(http.MethodPost, "/api/approvals/"+s.pendingID(), `{"decision":"approved","by":"sara","revision":1}`)
	if got := s.engineStatus(runID); got != store.RunFailed {
		t.Fatalf("status: got %s, want failed", got)
	}
	run, _, err := s.store.LoadRun(runID)
	if err != nil || run.Result != nil {
		t.Fatalf("the output was stored: %+v %v", run.Result, err)
	}
	stream, err := s.store.Events(runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	last := stream[len(stream)-1]
	if last.Type != events.TypeRunError || last.Code != "output_invalid" || !strings.Contains(last.Message, "/refunded") {
		t.Errorf("the run ended with %+v, want the output_invalid code naming /refunded", last)
	}
	_, read := s.do(http.MethodGet, "/api/runs/"+runID, "")
	_, sse := s.do(http.MethodGet, "/api/runs/"+runID+"/events", "")
	for where, text := range map[string]string{"the run API": read, "the stream": sse, "the message": last.Message} {
		if strings.Contains(text, "hostile-value") {
			t.Errorf("%s holds the refused output", where)
		}
	}
}

func TestAnOutputThatMatchesItsSchemaStillFinishesTheRun(t *testing.T) {
	s := newSite(t)
	s.stub.On("", workertestOutput(refundOutput(true)))
	runID := s.startRefund()
	s.engine.Wait()
	s.do(http.MethodPost, "/api/approvals/"+s.pendingID(), `{"decision":"approved","by":"sara","revision":1}`)
	if got := s.engineStatus(runID); got != store.RunCompleted {
		t.Fatalf("status: got %s, want completed", got)
	}
}

// refundOutput is the refund agent's output with refunded set to a value a test picks.
func refundOutput(refunded any) map[string]any {
	return map[string]any{"refunded": refunded, amountKey: 140, "reply": replyText}
}

func workertestOutput(value any) workertest.Script {
	return workertest.Script{Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
		return wire.OutputResponse{Output: value}, nil
	}}
}
