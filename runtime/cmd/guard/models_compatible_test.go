package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/models"
)

const (
	mistralHost   = "api.mistral.ai"
	mistralKey    = "MISTRAL_API_KEY"
	mistralSecret = "mistral-SENTINEL-guard"
)

func compatibleTable(address string, hosts ...string) *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"mistral": {
			Driver: driverCompat, Settings: map[string]any{urlSetting: address}, Hosts: hosts,
			Env: []connections.EnvKey{{Setting: keySetting, Key: mistralKey}},
		},
	}}
}

func compatibleServing(t *testing.T) serving {
	t.Helper()
	return modelsServing(t, map[string]string{mistralKey: mistralSecret}, "--models-live")
}

func fencedMistral(t *testing.T) (*vendortest.Server, models.Caller) {
	t.Helper()
	s := vendortest.New(mistralHost)
	t.Cleanup(s.Close)
	resolver := vendortest.NewResolver().Answer(mistralHost, "203.0.113.20")
	fence := connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}
	table := compatibleTable("https://"+mistralHost+"/v1", mistralHost)
	caller, err := fencedCallerOf(compatibleServing(t), table, "mistral", fence)
	if err != nil {
		t.Fatal(err)
	}
	return s, caller
}

const fencedAnswer = `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"id":"Ab3dEf7hI",` +
	`"function":{"name":"answer","arguments":"{\"ok\":true}"}}]}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`

func TestAC1ChatStreamToolCallAndEmbeddingCrossTheTransportFence(t *testing.T) {
	s, caller := fencedMistral(t)
	stream := "data: " + strings.Replace(strings.Replace(fencedAnswer, `"message"`, `"delta"`, 1), `"tool_calls":[{"id"`,
		`"tool_calls":[{"index":0,"id"`, 1) + "\n\ndata: [DONE]\n\n"
	s.Script(vendortest.Answer{Body: fencedAnswer}, vendortest.Answer{Body: stream},
		vendortest.Answer{Body: `{"data":[{"index":0,"embedding":[0.1,0.2]}],"usage":{"prompt_tokens":3}}`})
	req := models.Request{
		Model: "mistral-small-2506", Input: map[string]any{}, Schema: json.RawMessage(`{}`), MaxTokens: 9,
	}
	if answer := caller.Call(context.Background(), req); answer.Outcome != models.OutcomeAnswered {
		t.Fatalf("chat %+v", answer)
	}
	req.OnText = func(string) {}
	if answer := caller.Call(context.Background(), req); answer.Outcome != models.OutcomeAnswered {
		t.Fatalf("stream %+v", answer)
	}
	embedder, _ := caller.(models.Embedder)
	embedded := embedder.Embed(context.Background(), models.EmbedRequest{Model: "mistral-embed", Texts: []string{"hi"}})
	if embedded.Outcome != models.OutcomeAnswered {
		t.Fatalf("embed %+v", embedded)
	}
	seen := s.Seen()
	if len(seen) != 3 || seen[0].Path != "/v1/chat/completions" || seen[2].Path != "/v1/embeddings" ||
		seen[0].Header.Get("authorization") != "Bearer "+mistralSecret {
		t.Fatalf("seen %+v", seen)
	}
	if dialed := s.Dialed(); dialed[0] != "203.0.113.20:443" {
		t.Fatalf("the fence must dial the checked address, got %v", dialed)
	}
}

func TestAC2ABaseAddressOutsideTheConnectionsHostsIsRefusedAtStart(t *testing.T) {
	cases := map[string]*connections.Table{
		"outside":  compatibleTable("https://api.mistral.ai/v1", "other.example"),
		"no hosts": compatibleTable("https://api.mistral.ai/v1"),
		"plain":    compatibleTable("http://api.mistral.ai/v1", mistralHost),
		"local":    compatibleTable("https://localhost:8080/v1", "localhost"),
	}
	for name, table := range cases {
		_, err := liveModels(compatibleServing(t), table)
		if err == nil || strings.Contains(err.Error(), mistralSecret) {
			t.Errorf("%s: a base address the connection does not declare must stop the guard, got %v", name, err)
		}
	}
}

func TestAC3ARedirectAwayFromTheDeclaredHostIsRefusedBeforeItLeaves(t *testing.T) {
	s, caller := fencedMistral(t)
	s.Script(vendortest.Answer{Location: "https://evil.example/v1/chat/completions"})
	answer := caller.Call(context.Background(), models.Request{Model: "m", Input: map[string]any{}, MaxTokens: 1})
	if answer.Outcome == models.OutcomeAnswered || len(s.Seen()) != 1 {
		t.Fatalf("a redirect off the declared host must be refused, got %+v after %d", answer, len(s.Seen()))
	}
	if strings.Contains(answer.Reason, mistralSecret) {
		t.Fatalf("the sentence carries the key: %s", answer.Reason)
	}
}

func TestAC5AKeyReflectedInA401NeverReachesTheSentence(t *testing.T) {
	s, caller := fencedMistral(t)
	s.Script(vendortest.Answer{Status: 401, Reflect: true})
	answer := caller.Call(context.Background(), models.Request{Model: "m", Input: map[string]any{}, MaxTokens: 1})
	if answer.Outcome != models.OutcomeRefused || strings.Contains(answer.Reason, mistralSecret) {
		t.Fatalf("answer %+v", answer)
	}
}
