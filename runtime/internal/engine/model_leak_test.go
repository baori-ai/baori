package engine_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/models"
	adapter "github.com/baori-ai/baori/runtime/internal/models/anthropic"
)

const leakKey = "sk-ant-SENTINEL-leak"

type echoing struct {
	mu       sync.Mutex
	statuses []int
}

func (e *echoing) Do(req *http.Request) (*http.Response, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.statuses) == 0 {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	status := e.statuses[0]
	e.statuses = e.statuses[1:]
	body := `{"error":"` + req.Header.Get("x-api-key") + `"}`
	if status == http.StatusOK {
		body = `{"content":[{"type":"tool_use","name":"answer","input":{"wrong":"` +
			req.Header.Get("x-api-key") + `"}}],"usage":{"input_tokens":1,"output_tokens":1}}`
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestAC2TheKeyIsInNoEventLogOrErrorSentenceOfALiveRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		var logs strings.Builder
		client := adapter.New(leakKey, &echoing{statuses: []int{429, 200, 200, 401}})
		b.engine.Close()
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
			Logger: slog.New(slog.NewTextHandler(&logs, nil)),
			Models: &engine.Models{Table: liveTable(), Callers: map[string]models.Caller{anthropic: client}},
		})
		runID := b.runToRest(decodePlan(t, livePlan("1", aiFallen)), map[string]any{})
		data, err := json.Marshal(b.events(runID))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data) + logs.String() + b.stepResult(runID, "type").Error
		if strings.Contains(text, leakKey) || strings.Contains(text, "SENTINEL") {
			t.Fatalf("the key leaked: %s", text)
		}
	})
}
