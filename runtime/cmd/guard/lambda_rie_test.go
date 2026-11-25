//go:build dockerproofs

package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

// lambdaImageEnv opts a machine into the Lambda-under-RIE proof by naming the built image. It is set only once the
// section 11.2 image is built, so the default go test skips this cleanly.
const lambdaImageEnv = "BAORI_TEST_LAMBDA_IMAGE"

// Proves AC-5.
// TestAC5TheLambdaImageStartsGuardAndWorkerUnderRIEAndAnswersARun proves A2: one image on provided:al2023 whose custom
// runtime bootstrap starts the Go Guard and the pinned Node worker together answers a Run under the Lambda Runtime
// Interface Emulator, and the local cold and warm start times are recorded labelled local, not Lambda.
func TestAC5TheLambdaImageStartsGuardAndWorkerUnderRIEAndAnswersARun(t *testing.T) {
	image := os.Getenv(lambdaImageEnv)
	if image == "" {
		t.Fatalf("the dockerproofs build needs %s set to the built Lambda image", lambdaImageEnv)
	}
	port := freePort(t)
	run := exec.CommandContext(context.Background(), "docker", "run", "--rm", "-d", "-p", port+":8080", image) //nolint:gosec // the built image
	id, err := run.Output()
	if err != nil {
		t.Fatalf("starting the image under the RIE: %v", err)
	}
	container := strings.TrimSpace(string(id))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", container).Run() }) //nolint:gosec // the container this test started
	invoke := "http://127.0.0.1:" + port + "/2015-03-31/functions/function/invocations"

	cold, body := answerRun(t, invoke, 60*time.Second)
	if !strings.Contains(body, `"guard":"started"`) || !strings.Contains(body, `"worker":"started"`) {
		t.Fatalf("the Guard and worker did not both start; the run answered %s", body)
	}
	if !strings.Contains(body, `"answered":true`) {
		t.Fatalf("the run was not answered: %s", body)
	}
	warm, _ := answerRun(t, invoke, 10*time.Second)
	t.Logf("LOCAL RIE start times (local Docker, NOT Lambda/AWS): cold=%s warm=%s; answer=%s", cold, warm, body)
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return port
}

// answerRun invokes the function through the RIE until it answers 200, timing the first success. The cold call waits
// out the container start; the warm call should answer at once.
func answerRun(t *testing.T, invoke string, within time.Duration) (time.Duration, string) {
	t.Helper()
	start := time.Now()
	deadline := start.Add(within)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		status, body := invokeOnce(invoke)
		if status == http.StatusOK && strings.Contains(body, `"answered":true`) {
			return time.Since(start), body
		}
		if time.Now().After(deadline) {
			t.Fatalf("the image never answered a run within %s; last status %d body %s", within, status, body)
		}
		<-tick.C
	}
}

func invokeOnce(invoke string) (int, string) {
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, invoke, strings.NewReader(lambdart.PingEvent))
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, ""
	}
	defer func() { _ = answer.Body.Close() }()
	body, _ := io.ReadAll(answer.Body)
	return answer.StatusCode, string(body)
}
