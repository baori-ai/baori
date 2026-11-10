package local_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/local"
)

const localStream = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"answer",` +
	`"arguments":"{\"type\":"}}]}}]}` + "\n\n" +
	`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"x\"}"}}]},` +
	`"finish_reason":"tool_calls"}]}` + "\n\n" +
	`data: [DONE]` + "\n\n"

func streamLocal(t *testing.T, reply string) (models.Answer, []string) {
	t.Helper()
	s := &server{reply: reply}
	client, err := local.New(s.start(t), sentinel, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	var pieces []string
	req := request()
	req.OnText = func(text string) { pieces = append(pieces, text) }
	return client.Call(context.Background(), req), pieces
}

// Proves AC-31.
func TestAC31ALocalStreamFromItsHttptestServerJoinsToTheAnswer(t *testing.T) {
	answer, pieces := streamLocal(t, localStream)
	if answer.Outcome != models.OutcomeAnswered || strings.Join(pieces, "") != `{"type":"x"}` {
		t.Fatalf("answer %+v, pieces %q", answer, pieces)
	}
	if !answer.Estimate || answer.TokensOut != 64 {
		t.Fatalf("a stream with no usage frame counts its most as an estimate, got %+v", answer)
	}
}

// Proves AC-32.
func TestAC32ALocalStreamThatBreaksHalfwayIsATimeout(t *testing.T) {
	half := strings.SplitAfter(localStream, "\n\n")[0]
	answer, pieces := streamLocal(t, half)
	if answer.Outcome != models.OutcomeTimeout || len(pieces) != 1 {
		t.Fatalf("answer %+v, pieces %q", answer, pieces)
	}
	bad, _ := streamLocal(t, "data: echo "+sentinel+"\n\n")
	if bad.Outcome != models.OutcomeTransient || strings.Contains(bad.Reason, sentinel) {
		t.Fatalf("bad frame %+v", bad)
	}
}
