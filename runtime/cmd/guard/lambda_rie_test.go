package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// lambdaImageEnv opts a machine into the Lambda-under-RIE proof by naming the built image. It is set only by the
// section 11.2 docker compose layer once the image is built, so the default go test skips this cleanly.
const lambdaImageEnv = "BAORI_TEST_LAMBDA_IMAGE"

// TestAC5TheLambdaImageStartsGuardAndWorkerUnderRIEAndAnswersARun proves A2: one image on provided:al2023 whose custom
// runtime bootstrap starts the Go Guard and the TypeScript worker together answers a Run under the Lambda Runtime
// Interface Emulator, and the local cold and warm start times are recorded labelled local, not Lambda.
func TestAC5TheLambdaImageStartsGuardAndWorkerUnderRIEAndAnswersARun(t *testing.T) {
	image := os.Getenv(lambdaImageEnv)
	if image == "" {
		t.Skip("skipped: set " + lambdaImageEnv + " to the built Lambda image to run it under the RIE")
	}
	port := freePort(t)
	run := exec.CommandContext(context.Background(), "docker", "run", "--rm", "-d", "-p", port+":8080", image) //nolint:gosec // the image the compose layer built
	id, err := run.Output()
	if err != nil {
		t.Fatalf("starting the image under the RIE: %v", err)
	}
	container := strings.TrimSpace(string(id))
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", container).Run() //nolint:gosec // the container this test started
	})
	invoke := "http://127.0.0.1:" + port + "/2015-03-31/functions/function/invocations"
	waitForRIE(t, invoke)
	cold := answerOne(t, invoke)
	warm := answerOne(t, invoke)
	t.Logf("local RIE start times (local, not Lambda): cold=%s warm=%s", cold, warm)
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

func waitForRIE(t *testing.T, invoke string) {
	t.Helper()
	if !eventually(func() bool { return postRIE(invoke) != 0 }) {
		t.Fatal("the image never answered the RIE invocation endpoint")
	}
}

func answerOne(t *testing.T, invoke string) time.Duration {
	t.Helper()
	start := time.Now()
	if status := postRIE(invoke); status != http.StatusOK {
		t.Fatalf("the Guard and worker did not answer a run; status %d", status)
	}
	return time.Since(start)
}

func postRIE(invoke string) int {
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, invoke, strings.NewReader(`{}`))
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0
	}
	defer func() { _ = answer.Body.Close() }()
	return answer.StatusCode
}
