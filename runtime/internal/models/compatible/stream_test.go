package compatible_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/compatible"
)

const mistralStream = `data: {"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}` + "\n\n" +
	`data: {"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"id":"Ab3dEf7hI","index":0,"function":` +
	`{"name":"answer","arguments":"{\"type\": \"refund\"}"}}]},"finish_reason":"tool_calls"}],` +
	`"usage":{"prompt_tokens":40,"completion_tokens":6,"total_tokens":46}}` + "\n\n" +
	`data: [DONE]` + "\n\n"

func TestAC9AStreamAsksForUsageAndReadsTheMistralUsageFrame(t *testing.T) {
	s := &stub{status: 200, body: mistralStream}
	client, _ := compatible.New(base, sentinel, s)
	var pieces []string
	req := request()
	req.OnText = func(text string) { pieces = append(pieces, text) }
	answer := client.Call(context.Background(), req)
	if options, _ := s.sent["stream_options"].(map[string]any); options["include_usage"] != true {
		t.Fatalf("a stream must ask for its usage, sent %v", s.sent)
	}
	if answer.Outcome != models.OutcomeAnswered || answer.TokensIn != 40 || answer.Estimate {
		t.Fatalf("answer %+v", answer)
	}
	if strings.Join(pieces, "") != `{"type": "refund"}` {
		t.Fatalf("pieces %q", pieces)
	}
}

func TestAC9AStreamWithoutUsageIsAnEstimate(t *testing.T) {
	bare := strings.Replace(mistralStream, `,"usage":{"prompt_tokens":40,"completion_tokens":6,"total_tokens":46}`, "", 1)
	client, _ := compatible.New(base, sentinel, &stub{status: 200, body: bare})
	req := request()
	req.OnText = func(string) {}
	if answer := client.Call(context.Background(), req); !answer.Estimate || answer.TokensOut != 256 {
		t.Fatalf("answer %+v", answer)
	}
}
