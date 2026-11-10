package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

const found = `{"structuredContent":{"issues":[]},"content":[{"type":"text","text":"none"}]}`

func TestCallGivesTheStructuredContentAndSendsTheNameAndArguments(t *testing.T) {
	f := newServer(t)
	f.on(methodCall, func(w http.ResponseWriter, id, _ json.RawMessage) {
		result(w, id, json.RawMessage(found))
	})
	got, err := f.client().Call(context.Background(), "search_issues", json.RawMessage(`{"query":"late"}`))
	if err != nil || string(got.Structured) != `{"issues":[]}` || got.IsError {
		t.Fatalf("got %+v and %v, want the structured content", got, err)
	}
	sent := string(f.seen(methodCall)[0].Params)
	if sent != `{"arguments":{"query":"late"},"name":"search_issues"}` {
		t.Errorf("got params %s", sent)
	}
}

func TestCallWithNoArgumentsSendsAnEmptyObject(t *testing.T) {
	f := newServer(t)
	f.on(methodCall, func(w http.ResponseWriter, id, _ json.RawMessage) { result(w, id, map[string]any{}) })
	if _, err := f.client().Call(context.Background(), "ping", nil); err != nil {
		t.Fatalf("got %v", err)
	}
	if sent := string(f.seen(methodCall)[0].Params); sent != `{"arguments":{},"name":"ping"}` {
		t.Errorf("got params %s", sent)
	}
}

func TestAnAnswerMarkedAsAnErrorCarriesTheServerText(t *testing.T) {
	f := newServer(t)
	f.on(methodCall, func(w http.ResponseWriter, id, _ json.RawMessage) {
		blocks := `[{"type":"text","text":"no such issue"},{"type":"image"},{"type":"text","text":"try again"}]`
		result(w, id, json.RawMessage(`{"isError":true,"content":`+blocks+`}`))
	})
	got, err := f.client().Call(context.Background(), "get_issue", nil)
	if err != nil || !got.IsError || got.Text() != "no such issue\ntry again" {
		t.Errorf("got %+v, %q and %v, want the stated error and its text", got, got.Text(), err)
	}
	if text := (Result{Content: json.RawMessage(`"plain"`)}).Text(); text != "" {
		t.Errorf("got %q for content that is not a list of blocks, want nothing", text)
	}
}

func TestAc29RequestsOfTheServerAreRefusedAndTheCallStillCompletes(t *testing.T) {
	f := newServer(t)
	var logged bytes.Buffer
	asked := []string{"sampling/createMessage", "elicitation/create", "roots/list"}
	f.on(methodCall, func(w http.ResponseWriter, id, _ json.RawMessage) {
		messages := []string{`{"jsonrpc":"2.0","method":"notifications/progress","params":{}}`}
		for at, method := range asked {
			messages = append(messages, `{"jsonrpc":"2.0","id":"s`+string(rune('1'+at))+`","method":"`+method+`"}`)
		}
		events(w, append(messages, answerOf(id, found))...)
	})
	client := f.client()
	client.options.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	got, err := client.Call(context.Background(), "search_issues", nil)
	if err != nil || string(got.Structured) != `{"issues":[]}` {
		t.Fatalf("got %+v and %v, want the call to complete", got, err)
	}
	refused := f.seen("")
	if len(refused) != len(asked) {
		t.Fatalf("got %d refusals, want one for each of %v", len(refused), asked)
	}
	for at, method := range asked {
		if refused[at].Error == nil || refused[at].Error.Code != codeMethod {
			t.Errorf("%s: got %+v, want a JSON-RPC error", method, refused[at])
		}
		if !strings.Contains(logged.String(), "method="+method) {
			t.Errorf("%s was not logged: %s", method, logged.String())
		}
	}
	usesToolsOnly(t, f)
}

func usesToolsOnly(t *testing.T, f *fakeServer) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, one := range f.calls {
		if strings.HasPrefix(one.Method, "resources/") || strings.HasPrefix(one.Method, "prompts/") {
			t.Errorf("the client asked for %s, and it uses tools only", one.Method)
		}
	}
}

func TestARefusalThatDoesNotArriveIsLoggedAndTheCallStillCompletes(t *testing.T) {
	f := newServer(t)
	var logged bytes.Buffer
	f.on(methodCall, func(w http.ResponseWriter, id, _ json.RawMessage) {
		events(w, `{"jsonrpc":"2.0","id":9,"method":"roots/list"}`, answerOf(id, `{}`))
	})
	f.on("", func(w http.ResponseWriter, _, _ json.RawMessage) { w.WriteHeader(http.StatusBadGateway) })
	client := f.client()
	client.options.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	if _, err := client.Call(context.Background(), "ping", nil); err != nil {
		t.Fatalf("got %v, want the call to complete", err)
	}
	if !strings.Contains(logged.String(), "the refusal did not reach the MCP server") {
		t.Errorf("got log %s", logged.String())
	}
}

func TestAc31AnAnswerThatTheToolIsUnknownOrTheInputRefusedIsDrift(t *testing.T) {
	cases := map[string]struct {
		code int
		want error
	}{
		"the input shape is refused": {codeParams, ErrDrift},
		"the tool is unknown":        {codeMethod, ErrDrift},
		"the server broke inside":    {-32603, ErrProtocol},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newServer(t)
			f.on(methodCall, func(w http.ResponseWriter, id, _ json.RawMessage) { failure(w, id, c.code) })
			_, err := f.client().Call(context.Background(), "gone", nil)
			if !errors.Is(err, c.want) || errors.Is(err, ErrNotSent) {
				t.Fatalf("got %v, want %v after the call left", err, c.want)
			}
			if strings.Contains(err.Error(), "server text") {
				t.Errorf("got %q, which echoes the server", err)
			}
		})
	}
}

func TestACallThatFailsBeforeItLeavesSaysItWasNotSent(t *testing.T) {
	f := newServer(t)
	f.version = oldVersion
	_, err := f.client().Call(context.Background(), "create_issue", nil)
	if !errors.Is(err, ErrNotSent) || !errors.Is(err, ErrVersion) {
		t.Errorf("got %v, want a version problem that says the call was not sent", err)
	}
	if len(f.seen(methodCall)) != 0 {
		t.Errorf("the server saw the call, want none")
	}
}

func TestAnAnswerThatIsNotAnMcpAnswerIsRefused(t *testing.T) {
	write := func(body string) func(http.ResponseWriter, json.RawMessage, json.RawMessage) {
		return func(w http.ResponseWriter, _, _ json.RawMessage) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}
	}
	stream := func(messages ...string) func(http.ResponseWriter, json.RawMessage, json.RawMessage) {
		return func(w http.ResponseWriter, _, _ json.RawMessage) { events(w, messages...) }
	}
	cases := map[string]func(http.ResponseWriter, json.RawMessage, json.RawMessage){
		"the body is not JSON":              write("<html>"),
		"the answer is to another call":     write(`{"jsonrpc":"2.0","id":99,"result":{}}`),
		"the answer holds no result":        write(`{"jsonrpc":"2.0","id":2}`),
		"the body is only a notification":   write(`{"jsonrpc":"2.0","method":"notifications/progress"}`),
		"the result is not a tool answer":   write(`{"jsonrpc":"2.0","id":2,"result":[]}`),
		"the stream ends with no answer":    stream(`{"jsonrpc":"2.0","method":"notifications/progress"}`),
		"the stream holds text that is not": stream("not json"),
		"the initialize states no version":  nil,
	}
	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			f := newServer(t)
			f.on(methodCall, handler)
			if handler == nil {
				f.on(methodInitialize, write(`{"jsonrpc":"2.0","id":1,"result":{}}`))
			}
			if _, err := f.client().Call(context.Background(), "ping", nil); !errors.Is(err, ErrProtocol) {
				t.Errorf("got %v, want ErrProtocol", err)
			}
		})
	}
}
