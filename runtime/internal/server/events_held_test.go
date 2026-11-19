package server_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const heldTotal = "total"

// answeredWithin posts body to path with the dev key and gives the status and body, failing past one second.
func answeredWithin(t *testing.T, s *site, path, body string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", devBearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s was not answered within a second: %v", path, err)
	}
	defer closeBody(resp)
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

// heldRefund starts a refund whose first tool call blocks until the test ends, and gives its run id once it is there.
func heldRefund(t *testing.T, s *site) string {
	t.Helper()
	reached, release := make(chan struct{}, 1), make(chan struct{})
	t.Cleanup(func() { close(release) })
	s.stub.On(orderPath, workertest.Script{
		Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			select {
			case reached <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return wire.ExecuteResponse{Output: map[string]any{"id": "1042", heldTotal: 140}}, nil
		},
	})
	held := s.startRefund()
	<-reached
	return held
}

func TestTD01M6HPC6M2YEAC39EventsAreNotBlockedByADrivenRun(t *testing.T) {
	s := newSite(t)
	held := heldRefund(t, s)
	status, body := answeredWithin(t, s, "/api/events", `{"name":"parcel.arrived","payload":{}}`)
	if status != http.StatusOK || !strings.Contains(body, `"delivered":0`) {
		t.Fatalf("POST /api/events gave %d %s, want 200 with nothing delivered", status, body)
	}
	status, body = answeredWithin(t, s, "/api/runs", ticketBody())
	if status != http.StatusAccepted || field(t, body, "runId") == "" || field(t, body, "runId") == held {
		t.Fatalf("a start beside the held run gave %d %s, want 202 with its own run id", status, body)
	}
	expect(t, "held run", s.status(held), "running")
}

func TestAC24ANinthDistinctEarlyEventForARunIsAnsweredRetryLater(t *testing.T) {
	s := newSite(t)
	held := heldRefund(t, s)
	for n := range 9 {
		body := fmt.Sprintf(`{"name":"parcel.arrived","runId":%q,"payload":{"n":%d}}`, held, n)
		status, answer := answeredWithin(t, s, "/api/events", body)
		want := map[bool]int{true: http.StatusServiceUnavailable, false: http.StatusOK}[n == 8]
		if status != want {
			t.Fatalf("early event %d gave %d %s, want %d", n, status, answer, want)
		}
		if n == 8 && !strings.Contains(answer, "retry later") {
			t.Errorf("the refusal does not say to retry later: %s", answer)
		}
	}
}
