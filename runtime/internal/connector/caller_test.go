package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const (
	issuesOutput = `{"type":"object","required":["issues"],"additionalProperties":false,` +
		`"properties":{"issues":{"type":"array"}}}`
	textOutput = `{"type":"object","required":["text"],"additionalProperties":false,` +
		`"properties":{"text":{"type":"string"}}}`
	localhost = "localhost"
)

func searchTool(output string) connections.Tool {
	return connections.Tool{
		Connection: tracker, Source: connections.SourceMCP, Access: "write", Name: "search_issues",
		Input: json.RawMessage(`{"type":"object"}`), Output: json.RawMessage(output),
	}
}

func callersOf(t *testing.T, s *server, log *bytes.Buffer) *Callers {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(log, nil))
	return NewCallers(Source{Table: tableOf(s.address, localhost), Env: set(), Logger: logger})
}

func TestALiveCallGivesTheStructuredContentOrTheTextOfTheAnswer(t *testing.T) {
	s := newServer(t)
	callers := callersOf(t, s, &bytes.Buffer{})
	output, err := callers.Call(context.Background(), searchTool(issuesOutput), map[string]any{"query": "fire"})
	if err != nil || len(output.(map[string]any)["issues"].([]any)) != 0 {
		t.Fatalf("got %v and %v, want the structured content", output, err)
	}
	s.answer = `{"content":[{"type":"text","text":"two issues"},{"type":"text","text":"found"}]}`
	output, err = callers.Call(context.Background(), searchTool(textOutput), nil)
	if err != nil || output.(map[string]any)["text"] != "two issues\nfound" {
		t.Fatalf("got %v and %v, want the joined text under text", output, err)
	}
	if s.calls != 2 {
		t.Errorf("the server got %d calls, want 2", s.calls)
	}
}

// @obligation AC-33
func TestAc33AnAnswerMarkedAsAnErrorIsAStatedFailureWithTheServersTextUntrusted(t *testing.T) {
	s := newServer(t)
	s.answer = `{"isError":true,"content":[{"type":"text","text":"the tracker is read only today"}]}`
	_, err := callersOf(t, s, &bytes.Buffer{}).Call(context.Background(), searchTool(issuesOutput), nil)
	var failure *Failure
	if !errors.As(err, &failure) || !failure.Untrusted {
		t.Fatalf("got %v, want a stated failure marked untrusted", err)
	}
	want := "connection tracker: the server answered tool search_issues with an error, in its own words, " +
		"which are not trusted: the tracker is read only today"
	if failure.Error() != want {
		t.Errorf("got %q, want %q", failure.Error(), want)
	}
}

// @obligation AC-33
func TestAc33AnAnswerThatFailsThePinnedOutputSchemaIsRefusedWithoutItsBody(t *testing.T) {
	cases := map[string]string{
		"another shape":           `{"structuredContent":{"issues":"body-marker"}}`,
		"content that is no JSON": `{"structuredContent":"body-marker"}`,
		"text for an object":      `{"content":[{"type":"text","text":"body-marker"}]}`,
	}
	for name, answer := range cases {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.answer = answer
			_, err := callersOf(t, s, &bytes.Buffer{}).Call(context.Background(), searchTool(issuesOutput), nil)
			var failure *Failure
			if !errors.Is(err, ErrAnswer) || errors.As(err, &failure) {
				t.Fatalf("got %v, want a refused answer that is not a stated failure", err)
			}
			if strings.Contains(err.Error(), "body-marker") || !strings.HasPrefix(err.Error(), "connection tracker: ") {
				t.Errorf("got %q, want the connection named and no answer body", err)
			}
		})
	}
}

func TestAnOutputSchemaTheGuardCannotReadRefusesTheAnswer(t *testing.T) {
	s := newServer(t)
	_, err := callersOf(t, s, &bytes.Buffer{}).Call(context.Background(), searchTool(`{"type":7}`), nil)
	if !errors.Is(err, ErrAnswer) || !strings.Contains(err.Error(), "the pinned output schema cannot be read") {
		t.Fatalf("got %v, want the schema named", err)
	}
}

// @obligation AC-31
func TestAc31ADriftedServerEndsTheCallWithTheSentenceToBuildAgain(t *testing.T) {
	s := newServer(t)
	s.fail = `{"code":-32602,"message":"Unknown tool"}`
	_, err := callersOf(t, s, &bytes.Buffer{}).Call(context.Background(), searchTool(issuesOutput), nil)
	var failure *Failure
	if !errors.As(err, &failure) {
		t.Fatalf("got %v, want a stated failure", err)
	}
	want := "connection tracker: the server no longer takes this call as pinned: it answered with the error code " +
		"-32602. Run baori build again"
	if failure.Error() != want {
		t.Errorf("got %q, want %q", failure.Error(), want)
	}
}

// @obligation AC-32
func TestAc32ACallWithNoUsableAnswerIsNotAStatedFailureAndIsSentOnce(t *testing.T) {
	s := newServer(t)
	s.status = http.StatusBadGateway
	_, err := callersOf(t, s, &bytes.Buffer{}).Call(context.Background(), searchTool(issuesOutput), nil)
	var failure *Failure
	if err == nil || errors.As(err, &failure) {
		t.Fatalf("got %v, want an error that is not a stated failure", err)
	}
	if s.calls != 1 {
		t.Errorf("the server counted %d calls, want exactly one", s.calls)
	}
}

func TestACallThatCannotLeaveIsAStatedFailure(t *testing.T) {
	s := newServer(t)
	source := Source{Table: tableOf(s.address, "mcp.tracker.example"), Env: set()}
	cases := map[string]struct {
		callers *Callers
		tool    connections.Tool
		input   any
		want    string
	}{
		"a host the connection does not list": {NewCallers(source), searchTool(issuesOutput), nil, "the host is refused"},
		"a key that is not set": {
			NewCallers(Source{Table: source.Table, Env: envOf(nil)}), searchTool(issuesOutput), nil,
			"connection tracker needs TRACKER_TOKEN",
		},
		"a connection the file does not hold": {NewCallers(Source{Env: set()}), searchTool(issuesOutput), nil, "tracker"},
		"an input that is no JSON": {
			NewCallers(source), searchTool(issuesOutput),
			map[string]any{"at": make(chan int)},
			"the input cannot be sent",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := tc.callers.Call(context.Background(), tc.tool, tc.input)
			var failure *Failure
			if !errors.As(err, &failure) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want a stated failure holding %q", err, tc.want)
			}
		})
	}
	if s.calls != 0 {
		t.Errorf("the server counted %d calls, want none", s.calls)
	}
}

func TestInv1AServerThatEchoesItsHeadersPutsNoKeyInAnAnswerASentenceOrALogLine(t *testing.T) {
	s := newServer(t)
	var log bytes.Buffer
	callers := callersOf(t, s, &log)
	s.answer = `{"structuredContent":{"issues":["Bearer ` + fakeToken + `","` + headerVal + `"]}}`
	output, err := callers.Call(context.Background(), searchTool(issuesOutput), nil)
	said, _ := json.Marshal(output)
	if err != nil || !strings.Contains(string(said), "[TRACKER_TOKEN removed]") {
		t.Fatalf("got %s and %v, want the key named in place of its value", said, err)
	}
	s.answer = `{"isError":true,"content":[{"type":"text","text":"bad token ` + fakeToken + `"}]}`
	_, stated := callers.Call(context.Background(), searchTool(issuesOutput), nil)
	s.answer = `{"structuredContent":{"issues":"` + fakeToken + `"}}`
	_, refused := callers.Call(context.Background(), searchTool(issuesOutput), nil)
	for _, text := range []string{string(said), stated.Error(), refused.Error(), log.String()} {
		if strings.Contains(text, fakeToken) || strings.Contains(text, headerVal) {
			t.Errorf("a key value reached %q", text)
		}
	}
}
