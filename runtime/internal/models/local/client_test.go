package local_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/local"
)

const sentinel = "sk-local-SENTINEL-0000"

// server is a local model on httptest that records each request's headers.
type server struct {
	mu      sync.Mutex
	headers []http.Header
	reply   string
}

func (s *server) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.headers = append(s.headers, r.Header.Clone())
		s.mu.Unlock()
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(s.reply))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func request() models.Request {
	return models.Request{
		Model: "llama3.1-8b", Prompt: "Classify.", Input: map[string]any{"a": 1},
		Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 64,
	}
}

const withUsage = `{"choices":[{"message":{"tool_calls":[{"function":` +
	`{"name":"answer","arguments":"{\"type\":\"x\"}"}}]}}],` +
	`"usage":{"prompt_tokens":40,"completion_tokens":5}}`

// Proves AC-29.
func TestAC29ANonLoopbackHostOrAnotherSchemeIsRefusedBeforeAnyRequest(t *testing.T) {
	for _, address := range []string{
		"http://10.0.0.5:11434", "http://models.example:11434", "ftp://127.0.0.1", "file:///tmp/x",
		"http://user:pw@127.0.0.1:1", "::not a url",
	} {
		if _, err := local.New(address, "", http.DefaultClient); err == nil {
			t.Errorf("%s was accepted", address)
		}
	}
	for _, address := range []string{"http://localhost:1", "https://127.0.0.1:1", "http://[::1]:1/"} {
		if _, err := local.New(address, "", http.DefaultClient); err != nil {
			t.Errorf("%s was refused: %v", address, err)
		}
	}
}

// Proves AC-29.
func TestAC29NoAuthorizationHeaderIsSentUnlessTheConnectionNamesAKey(t *testing.T) {
	s := &server{reply: withUsage}
	address := s.start(t)
	bare, _ := local.New(address, "", http.DefaultClient)
	keyed, _ := local.New(address, sentinel, http.DefaultClient)
	if answer := bare.Call(context.Background(), request()); answer.Outcome != models.OutcomeAnswered ||
		answer.TokensIn != 40 || answer.Estimate {
		t.Fatalf("answer %+v", answer)
	}
	keyed.Call(context.Background(), request())
	if s.headers[0].Get("Authorization") != "" || s.headers[1].Get("Authorization") != "Bearer "+sentinel {
		t.Fatalf("headers %v", s.headers)
	}
}

// Proves AC-30.
func TestAC30AServerWithNoUsageCountsTheMostInputPlusMaxOutputAsAnEstimate(t *testing.T) {
	s := &server{reply: strings.Replace(withUsage, `,"usage":{"prompt_tokens":40,"completion_tokens":5}`, "", 1)}
	client, _ := local.New(s.start(t), "", http.DefaultClient)
	answer := client.Call(context.Background(), request())
	if !answer.Estimate || answer.TokensIn != models.MostTokensIn(request()) || answer.TokensOut != 64 {
		t.Fatalf("answer %+v", answer)
	}
}

// Proves AC-28.
func TestAC28AnErrorFromTheLocalServerCarriesNoBodyAndNoKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom "+r.Header.Get("Authorization"), http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	client, _ := local.New(srv.URL, sentinel, http.DefaultClient)
	answer := client.Call(context.Background(), request())
	if answer.Outcome != models.OutcomeTransient || strings.Contains(answer.Reason, sentinel) ||
		strings.Contains(answer.Reason, "boom") {
		t.Fatalf("answer %+v", answer)
	}
}

// Proves AC-29.
func TestAC29ARefusedAddressIsNamedWithoutItsUserOrPassword(t *testing.T) {
	for _, address := range []string{"http://admin:s3cret-pw@10.0.0.5:11434", "http://admin:s3cret-pw@127.0.0.1:1"} {
		_, err := local.New(address, "", http.DefaultClient)
		if err == nil {
			t.Fatalf("%s was accepted", address)
		}
		if strings.Contains(err.Error(), "s3cret-pw") || strings.Contains(err.Error(), "admin") {
			t.Errorf("the refusal %q names the address's user or password", err)
		}
	}
}
