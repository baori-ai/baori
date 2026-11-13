package chat_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

func waitThree() http.Header {
	header := http.Header{}
	header.Set("retry-after", "3")
	return header
}

func embed(s *stub, texts ...string) models.Embedded {
	e := &chat.Embedder{URL: "https://embed.test/v1/embeddings", Named: "embed.test", Key: sentinel, Doer: s}
	return e.Embed(context.Background(), models.EmbedRequest{Model: "text-embedding-3-small", Texts: texts})
}

func TestAC45AnEmbeddingCallSendsTheTextsWithTheKeyAsABearerAndGivesAVectorPerText(t *testing.T) {
	s := &stub{status: 200, body: `{"data":[{"index":1,"embedding":[0.3,0.4]},{"index":0,"embedding":[0.1,0.2]}],` +
		`"usage":{"prompt_tokens":7}}`}
	got := embed(s, "returns", "worn shoes")
	if got.Outcome != models.OutcomeAnswered || got.TokensIn != 7 || got.Estimate || got.RequestID != "req_1" ||
		got.Vectors[0][0] != 0.1 || got.Vectors[1][1] != 0.4 {
		t.Fatalf("got %+v", got)
	}
	if s.request.Header.Get("authorization") != "Bearer "+sentinel || s.sent["model"] != "text-embedding-3-small" {
		t.Fatalf("sent %v with %v", s.sent, s.request.Header)
	}
}

func TestAC45AServerWithNoUsageIsCountedAtItsMostAndANoKeyCallSendsNoHeader(t *testing.T) {
	s := &stub{status: 200, body: `{"data":[{"index":0,"embedding":[1]}]}`}
	e := &chat.Embedder{URL: "http://127.0.0.1/v1/embeddings", Named: "local", Doer: s}
	got := e.Embed(context.Background(), models.EmbedRequest{Model: "nomic", Texts: []string{"ab"}})
	if !got.Estimate || got.TokensIn != 2 || s.request.Header.Get("authorization") != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestEveryWayAnEmbeddingCallFailsIsAnOutcomeWithNoBodyAndNoKey(t *testing.T) {
	cases := map[string]struct {
		stub *stub
		want string
	}{
		"rate limited": {&stub{status: 429, header: waitThree()}, models.OutcomeTransient},
		"refused":      {&stub{status: 401}, models.OutcomeRefused},
		"not json":     {&stub{status: 200, body: "<html>"}, models.OutcomeTransient},
		"no vector":    {&stub{status: 200, body: `{"data":[]}`}, models.OutcomeInvalid},
		"stray index":  {&stub{status: 200, body: `{"data":[{"index":5,"embedding":[1]}]}`}, models.OutcomeInvalid},
		"no network":   {&stub{err: errors.New("dial " + sentinel)}, models.OutcomeTransient},
	}
	for name, each := range cases {
		got := embed(each.stub, "returns")
		if got.Outcome != each.want || strings.Contains(got.Reason, sentinel) || strings.Contains(got.Reason, "echo") {
			t.Errorf("%s gave %+v", name, got)
		}
	}
	if got := embed(&stub{status: 429, header: waitThree()}, "x"); got.RetryAfter.Seconds() != 3 {
		t.Errorf("the wait asked for was not kept: %+v", got)
	}
	bad := &chat.Embedder{URL: "://bad", Named: "bad", Doer: &stub{status: 200}}
	got := bad.Embed(context.Background(), models.EmbedRequest{Texts: []string{"x"}})
	if got.Outcome != models.OutcomeRefused {
		t.Errorf("a bad address gave %+v", got)
	}
}
