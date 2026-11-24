//go:build awssandbox

package sandbox_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The A8 settings: a guard key the sandbox image's keys file holds, the agent in its plans whose run waits (for an
// approval, say) and, when that agent needs one, its input as JSON. The image the sandbox deploys must be built with
// that plan and keys file; the stock image holds neither.
const (
	keyStreamKey   = "BAORI_AWS_SANDBOX_STREAM_KEY"
	keyStreamAgent = "BAORI_AWS_SANDBOX_STREAM_AGENT"
	keyStreamInput = "BAORI_AWS_SANDBOX_STREAM_INPUT"
	// streamWindow is how long the test can follow a stream: past Lambda's 15 minute ceiling, so the ceiling, not the
	// test, ends it. Run it with go test -timeout 30m.
	streamWindow = 17 * time.Minute
)

// @obligation AC-13
// A8: response streaming through the function address up to Lambda's 15 minute ceiling. The test deploys as the other
// sandbox tests do, caps the function at one copy so the run and its stream meet in the same guard, starts a run of
// the waiting agent through the function address and follows its event stream for as long as Lambda allows. It logs
// the time to the first byte, every piece with its offset, the bytes, the elapsed time and how the stream ended.
func TestSandboxStreamingCeiling(t *testing.T) {
	s := configured(t, append(deploying(), keyStreamKey, keyStreamAgent)...)
	if until, ok := t.Deadline(); ok && time.Until(until) < streamWindow+5*time.Minute {
		t.Fatal("A8 follows a stream for up to " + streamWindow.String() + "; run it with go test -timeout 30m")
	}
	made, environment := s.deployed(t)
	if err := made.ApplyScaling(t.Context(), environment, drivers.Scaling{Lanes: 1}); err != nil {
		t.Fatal(err)
	}
	address, err := lambda.Client{Call: s.client(lambda.Service)}.Address(t.Context(), environment.ID)
	if err != nil {
		t.Fatal(err)
	}
	runID := s.startWaitingRun(t, address)
	s.followStream(t, address, runID)
}

// signedCall sends one call to the function address, signed with SigV4 for the lambda service with the sandbox's own
// credentials, carrying the guard key in proxied.KeyHeader.
func (s sandbox) signedCall(t *testing.T, method, address, path string, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, strings.TrimSuffix(address, "/")+path,
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(proxied.KeyHeader, "Bearer "+os.Getenv(keyStreamKey))
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := os.Getenv(call.KeyToken); token != "" {
		req.Header.Set("X-Amz-Security-Token", token)
	}
	if _, err := sigv4.SignHTTP(req, sigv4.Scope{
		AccessKey: os.Getenv(call.KeyAccess), Secret: os.Getenv(call.KeySecret), Region: s.region,
		Service: lambda.Service, Time: time.Now(), NoChecksum: true,
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func (s sandbox) startWaitingRun(t *testing.T, address string) string {
	t.Helper()
	input := json.RawMessage(`{}`)
	if text := os.Getenv(keyStreamInput); text != "" {
		input = json.RawMessage(text)
	}
	body, err := json.Marshal(map[string]any{"agent": os.Getenv(keyStreamAgent), "input": input})
	if err != nil {
		t.Fatal(err)
	}
	resp := s.signedCall(t, http.MethodPost, address, "/api/runs", body)
	defer func() { _ = resp.Body.Close() }()
	var accepted struct {
		RunID string `json:"runId"`
	}
	read, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusAccepted || json.Unmarshal(read, &accepted) != nil || accepted.RunID == "" {
		t.Fatalf("starting the waiting run through the function address gave %d %s", resp.StatusCode, read)
	}
	return accepted.RunID
}

// followStream reads the run's event stream through the function address until it ends, logging each piece as it
// arrives and how the stream ended.
func (s sandbox) followStream(t *testing.T, address, runID string) {
	t.Helper()
	started := time.Now()
	resp := s.signedCall(t, http.MethodGet, address, "/api/runs/"+runID+"/events", nil)
	defer func() { _ = resp.Body.Close() }()
	t.Logf("A8 answer %d %s after %v", resp.StatusCode, resp.Header.Get("Content-Type"), time.Since(started))
	if resp.StatusCode != http.StatusOK {
		read, _ := io.ReadAll(resp.Body)
		t.Fatalf("the event stream was refused: %s", read)
	}
	var stream strings.Builder
	piece := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(piece)
		if n > 0 {
			stream.Write(piece[:n])
			t.Logf("A8 piece of %d bytes at %v: %q", n, time.Since(started), piece[:min(n, 120)])
		}
		if err != nil {
			t.Logf("A8 the stream ended after %v and %d bytes: %s; the run's terminal event arrived: %v",
				time.Since(started), stream.Len(), endCause(err), finished(stream.String()))
			return
		}
	}
}

// finished says whether the run's own terminal event is in the stream, the one way a caller of the function address
// tells a complete answer from a cut-off one.
func finished(stream string) bool {
	return strings.Contains(stream, `"type":"`+events.TypeRunFinished+`"`) ||
		strings.Contains(stream, `"type":"`+events.TypeRunError+`"`)
}

// endCause says how a stream ended: cleanly (the guard ended it, or Lambda closed it at a chunk boundary), cut
// mid-chunk (Lambda stopped it at the ceiling), or another error.
func endCause(err error) string {
	switch {
	case errors.Is(err, io.EOF):
		return "a clean end"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "cut mid-chunk: " + err.Error()
	}
	return "an error: " + err.Error()
}
