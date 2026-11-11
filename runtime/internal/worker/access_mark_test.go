package worker_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestAc58AMarkOfReadOrWriteInAWorkersAnswerIsNeverRead(t *testing.T) {
	for _, mark := range []string{`"access":"read"`, `"access":"write"`, `"step":{"access":"read"}`} {
		client, stub := serveStub(t)
		stub.On(stepPath, rawScript(http.StatusOK, `{"output":{"id":"ISSUE-8"},`+mark+`}`))
		answer, err := client.Execute(context.Background(), wire.ExecuteRequest{Path: stepPath})
		if err != nil {
			t.Fatalf("got %v, want the answer taken with its mark passed over", err)
		}
		kept, err := json.Marshal(answer)
		if err != nil || string(kept) != `{"output":{"id":"ISSUE-8"}}` {
			t.Errorf("got %s, %v, want the output alone: the guard reads no mark from a worker", kept, err)
		}
	}
}
