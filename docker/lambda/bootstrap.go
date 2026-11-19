// Command bootstrap is the custom runtime of the Phase A Lambda image. It starts the Go guard and the pinned Node
// worker together, waits until both are up, then drives the Lambda Runtime Interface loop: it reads each invocation,
// answers it with an explicit signal that both the guard and the worker started, and posts the response. It uses the
// standard library alone so the image needs no extra tools.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	guardAddr  = "127.0.0.1:4317"
	workerBase = "http://127.0.0.1:4318"
)

func main() {
	api := os.Getenv("AWS_LAMBDA_RUNTIME_API")
	if api == "" {
		fmt.Fprintln(os.Stderr, "bootstrap: AWS_LAMBDA_RUNTIME_API is not set")
		os.Exit(1)
	}
	start("/var/task/guard", "serve", "--store", "memory", "--addr", guardAddr,
		"--worker", workerBase, "--plans", "/var/task/plans", "--entries", "/var/task/entries.json")
	start("/var/task/node", "/var/task/worker.mjs")
	guardUp := waitTCP(guardAddr)
	version, workerUp := waitWorker()
	fmt.Fprintf(os.Stderr, "bootstrap: guard up=%v, worker up=%v (node %s)\n", guardUp, workerUp, version)
	loop(api, guardUp, workerUp, version)
}

func start(name string, args ...string) {
	cmd := exec.Command(name, args...) //nolint:gosec // fixed paths baked into the image
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: starting %s: %v\n", name, err)
	}
}

func waitTCP(address string) bool {
	for range 200 {
		conn, err := net.DialTimeout("tcp", address, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func waitWorker() (string, bool) {
	for range 200 {
		resp, err := http.Get(workerBase + "/version") //nolint:gosec // a fixed loopback address
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			return strings.TrimSpace(string(body)), true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", false
}

func loop(api string, guardUp, workerUp bool, version string) {
	base := "http://" + api + "/2018-06-01/runtime/invocation"
	for {
		resp, err := http.Get(base + "/next") //nolint:gosec // the runtime API the emulator sets
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		id := resp.Header.Get("Lambda-Runtime-Aws-Request-Id")
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		answer := fmt.Sprintf(`{"guard":%q,"worker":%q,"node":%q,"answered":true}`,
			upWord(guardUp), upWord(workerUp), version)
		post, err := http.Post(base+"/"+id+"/response", "application/json", strings.NewReader(answer)) //nolint:gosec // runtime API
		if err == nil {
			_, _ = io.Copy(io.Discard, post.Body)
			_ = post.Body.Close()
		}
	}
}

func upWord(up bool) string {
	if up {
		return "started"
	}
	return "down"
}
