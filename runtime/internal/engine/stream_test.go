package engine_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	adapter "github.com/baori-ai/baori/runtime/internal/models/anthropic"
	"github.com/baori-ai/baori/runtime/internal/models/local"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
)

// streaming answers each call by its next status: a 200 is a stream in the driver's format that carries the key in
// every field the adapter must not read, any other status echoes the key in its body, and none left never answers.
type streaming struct {
	mu       sync.Mutex
	chat     bool
	statuses []int
	whole    int
}

func (s *streaming) Do(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.statuses) == 0 {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	status := s.statuses[0]
	s.statuses = s.statuses[1:]
	key := req.Header.Get("x-api-key") + strings.TrimPrefix(req.Header.Get("authorization"), "Bearer ")
	body := `{"error":"` + key + `"}`
	sent, _ := io.ReadAll(req.Body)
	switch {
	case status == http.StatusOK && strings.Contains(string(sent), `"stream":true`):
		body = s.stream(key)
	case status == http.StatusOK:
		s.whole++
		body = `{"content":[{"type":"tool_use","name":"answer","input":{"type":"refund"}}],` +
			`"usage":{"input_tokens":1,"output_tokens":1}}`
	}
	return &http.Response{
		StatusCode: status, Header: http.Header{"X-Echo": {key}},
		Body: io.NopCloser(strings.NewReader(body)),
	}, nil
}

func (s *streaming) stream(key string) string {
	if s.chat {
		return `data: {"id":"` + key + `","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"answer",` +
			`"arguments":"{\"type\":"}}]}}]}` + "\n\n" +
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"refund\"}"}}]},` +
			`"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}` + "\n\ndata: [DONE]\n\n"
	}
	frame := func(data string) string { return "data: " + data + "\n\n" }
	return frame(`{"type":"message_start","message":{"id":"`+key+`","usage":{"input_tokens":1}}}`) +
		frame(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"answer","id":"`+
			key+`"}}`) +
		frame(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"type\":"}}`) +
		frame(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"refund\"}"}}`) +
		frame(`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`) +
		frame(`{"type":"message_stop"}`)
}

// tapped is every model.text the hub was handed.
type tapped struct {
	mu     sync.Mutex
	events []events.Event
}

func (t *tapped) tap(_ string, event events.Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, event)
}

func (t *tapped) joined() string {
	var all strings.Builder
	for _, event := range t.events {
		text, _ := event.Value[events.KeyText].(string)
		all.WriteString(text)
	}
	return all.String()
}

const leakSentinel = "SENTINEL"

func driverCallers(t *testing.T) map[string]func(doer *streaming) models.Caller {
	t.Helper()
	return map[string]func(doer *streaming) models.Caller{
		"anthropic": func(doer *streaming) models.Caller { return adapter.New("sk-ant-SENTINEL-1", doer) },
		"openai": func(doer *streaming) models.Caller {
			doer.chat = true
			return openai.New("sk-proj-SENTINEL-2", doer)
		},
		"local": func(doer *streaming) models.Caller {
			doer.chat = true
			client, err := local.New("http://127.0.0.1:11434", "sk-local-SENTINEL-3", doer)
			if err != nil {
				t.Fatal(err)
			}
			return client
		},
	}
}

func (b *bench) streamingEngine(caller models.Caller, logs io.Writer) *tapped {
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
		Models: &engine.Models{Table: liveTable(), Callers: map[string]models.Caller{anthropic: caller}},
	})
	seen := &tapped{}
	b.hub.Tap(seen.tap)
	return seen
}

// Proves AC-31.
func TestAC31AC28EachDriverStreamsTheAnswerLiveAndNoEventCarriesTheKey(t *testing.T) {
	for driver, makeCaller := range driverCallers(t) {
		t.Run(driver, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				var logs strings.Builder
				seen := b.streamingEngine(makeCaller(&streaming{statuses: []int{500, 200}}), &logs)
				runID := b.runToRest(decodePlan(b.t, livePlan("100", aiFallen)), map[string]any{})
				timedOut := b.runToRest(decodePlan(b.t, livePlan("100", aiFallen)), map[string]any{})
				b.liveOnly(seen, runID)
				b.noLeak(seen, logs.String(), runID, timedOut)
			})
		})
	}
}

// liveOnly checks the run's streamed text joined to the answer, each model.text held only its four fields, and the
// event log kept none.
func (b *bench) liveOnly(seen *tapped, runID string) {
	b.t.Helper()
	if got := seen.joined(); got != `{"type":"refund"}` {
		b.t.Fatalf("joined model.text %q", got)
	}
	for _, event := range seen.events {
		if event.Name != events.NameModelText || event.RunID != runID || len(event.Value) != 4 {
			b.t.Fatalf("a model.text carries only step, attempt id, sequence and text: %+v", event)
		}
	}
	if len(customOf(b.events(runID), events.NameModelText)) != 0 {
		b.t.Fatal("the event log keeps no model.text")
	}
}

// noLeak checks no stored or streamed event, log line or step error carries the key or a header.
func (b *bench) noLeak(seen *tapped, logs string, runIDs ...string) {
	b.t.Helper()
	text := logs
	for _, runID := range runIDs {
		data, err := json.Marshal(b.events(runID))
		if err != nil {
			b.t.Fatal(err)
		}
		text += string(data) + b.stepResult(runID, "type").Error
	}
	live, err := json.Marshal(seen.events)
	if err != nil {
		b.t.Fatal(err)
	}
	text += string(live)
	if strings.Contains(text, leakSentinel) || strings.Contains(text, "X-Echo") {
		b.t.Fatalf("the key or a header leaked: %s", text)
	}
}

// Proves AC-33.
func TestAC33AStepWhoseDataIsNotPublicSendsNoModelText(t *testing.T) {
	inBubble(t, func(b *bench) {
		doer := &streaming{statuses: []int{200}}
		seen := b.streamingEngine(driverCallers(t)["anthropic"](doer), io.Discard)
		marked := strings.Replace(aiFallen, `"type":{"type":"string"}`,
			`"type":{"type":"string","dataClass":"personal"}`, 1)
		runID := b.runToRest(decodePlan(b.t, livePlan("100", marked)), map[string]any{})
		if len(seen.events) != 0 || doer.whole != 1 {
			b.t.Fatalf("a personal step streamed %+v", seen.events)
		}
		if b.stepResult(runID, "type").Status != events.StatusDone {
			b.t.Fatalf("the step still answers, got %+v", b.stepResult(runID, "type"))
		}
	})
}
