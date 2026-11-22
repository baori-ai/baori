package callback_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	connection  = "openai"
	stepPath    = "type"
	responseOne = "resp_1"
	firstRun    = "run_1"
	answeredAs  = "answered"
	hookSecret  = "whsec_" + "c2VjcmV0LWtleS1mb3ItdGVzdHM="
	aiOutput    = `"output":{"type":"object","required":["type"],` +
		`"properties":{"type":{"type":"string","dataClass":"internal"}}}`
	quietStep = `{"id":"type","kind":"ai","step":"classify","model":"quiet",` + aiOutput
)

// fixture is a loopback OpenAI Responses API: the real driver talks HTTP to it in process. A response stays queued
// until the test finishes it.
type fixture struct {
	mu        sync.Mutex
	started   int
	bodies    map[string]string
	metadata  map[string]map[string]string
	cancelled []string
	fetched   int
	live      int
}

func newFixture() *fixture {
	return &fixture{bodies: map[string]string{}, metadata: map[string]map[string]string{}}
}

// Do serves one request of the driver.
func (f *fixture) Do(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := httptest.NewRecorder()
	id := strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/v1/responses/"), "/cancel")
	switch {
	case req.URL.Path == "/v1/chat/completions":
		f.live++
		_, _ = rec.Body.WriteString(`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[` +
			`{"function":{"name":"answer","arguments":"{\"type\":\"live\"}"}}]}}],` +
			`"usage":{"prompt_tokens":10,"completion_tokens":2}}`)
	case req.Method == http.MethodPost && req.URL.Path == "/v1/responses":
		var sent struct {
			Metadata map[string]string `json:"metadata"`
		}
		_ = json.NewDecoder(req.Body).Decode(&sent)
		f.started++
		id = "resp_" + strconv.Itoa(f.started)
		f.metadata[id] = sent.Metadata
		f.bodies[id] = `"status":"queued"`
		_, _ = rec.Body.WriteString(`{"id":"` + id + `","status":"queued"}`)
	case strings.HasSuffix(req.URL.Path, "/cancel"):
		f.cancelled = append(f.cancelled, id)
		f.bodies[id] = `"status":"cancelled"`
		_, _ = rec.Body.WriteString(`{"id":"` + id + `","status":"cancelled"}`)
	default:
		f.fetched++
		meta, _ := json.Marshal(f.metadata[id])
		_, _ = rec.Body.WriteString(`{"id":"` + id + `",` + f.bodies[id] + `,"metadata":` + string(meta) + `}`)
	}
	return rec.Result(), nil
}

// finish completes a response with the given kind, 100 tokens in and 8 out.
func (f *fixture) finish(id, kind string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	text, _ := json.Marshal(`{"type":"` + kind + `"}`)
	f.bodies[id] = `"status":"completed","output":[{"content":[{"type":"output_text","text":` + string(text) + `}]}],` +
		`"usage":{"input_tokens":100,"output_tokens":8}`
}

func (f *fixture) fail(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bodies[id] = `"status":"failed"`
}

func (f *fixture) counts() (started, fetched int, cancelled []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started, f.fetched, append([]string(nil), f.cancelled...)
}

func table() *models.Table {
	price := models.Price{In: 1000, Out: 1000, Currency: "EUR"}
	return &models.Table{Format: 1, Models: map[string][]models.Entry{
		"quiet": {{Driver: connection, Connection: connection, Model: "gpt-5-mini", MaxTokens: 100, Price: price}},
	}, Prompts: map[string]string{"classify": "Classify the ticket."}}
}

func modelsOf(f *fixture) *engine.Models {
	return &engine.Models{Table: table(), Callers: map[string]models.Caller{connection: openai.New("sk-test", f)}}
}

// guard is one guard process over a kept store: its engine and its model webhook.
type guard struct {
	t      *testing.T
	engine *engine.Engine
	hook   callback.Webhook
}

func newGuard(t *testing.T, kept store.Store, f *fixture, desk frontdesk.Desk, options engine.Options) *guard {
	t.Helper()
	options.Store, options.Worker, options.Hub = kept, workertest.New(), events.NewHub()
	options.Logger, options.Models = slog.New(slog.DiscardHandler), modelsOf(f)
	e := engine.New(options)
	t.Cleanup(e.Close)
	hook := callback.Webhook{
		Connection: connection, Tenant: "t1", Secret: func() (string, error) { return hookSecret, nil }, Desk: desk,
		Provider: e.Callbacks(), Answer: e.AnswerCallback, Now: time.Now,
		Logger: slog.New(slog.DiscardHandler),
	}
	return &guard{t: t, engine: e, hook: hook}
}

func planOf(t *testing.T, head, step string) *plan.Plan {
	t.Helper()
	text := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"connections":["openai:read"],` + head +
		`"steps":[` + step + `]}`
	p, err := plan.Decode(strings.NewReader(text))
	if err != nil {
		t.Fatalf("decoding the plan: %v", err)
	}
	return p
}

func (g *guard) start(p *plan.Plan) string {
	g.t.Helper()
	runID, err := g.engine.Start(engine.StartRequest{Plan: p, Input: map[string]any{}})
	if err != nil {
		g.t.Fatalf("starting the run: %v", err)
	}
	g.engine.Wait()
	return runID
}

// deliver posts a signed webhook delivery of the response's completion, under a delivery id, and gives its status.
func (g *guard) deliver(eventID, response string, at time.Time, secret string) int {
	g.t.Helper()
	body := `{"id":"` + eventID + `","type":"response.completed","created_at":1,"data":{"id":"` + response + `"}}`
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, callback.Path+connection,
		bytes.NewBufferString(body))
	req.Header = signed(eventID, body, at, secret)
	rec := httptest.NewRecorder()
	g.hook.ServeHTTP(rec, req)
	g.engine.Wait()
	return rec.Code
}

func signed(eventID, body string, at time.Time, secret string) http.Header {
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	mac := hmac.New(sha256.New, raw)
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac.Write([]byte(eventID + "." + stamp + "." + body))
	header := http.Header{}
	header.Set("webhook-id", eventID)
	header.Set("webhook-timestamp", stamp)
	header.Set("webhook-signature", "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return header
}

func loaded(t *testing.T, kept store.Store, runID string) (store.Run, store.StepResult) {
	t.Helper()
	run, steps, err := kept.LoadRun(runID)
	if err != nil {
		t.Fatalf("loading the run: %v", err)
	}
	for _, res := range steps {
		if res.Path == stepPath {
			return run, res
		}
	}
	return run, store.StepResult{}
}

func responseOf(res store.StepResult) string {
	marker, _ := res.Output.(map[string]any)
	id, _ := marker[callback.KeyResponse].(string)
	return id
}

func expect[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}
