package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

const (
	loopbackGuard = "127.0.0.1:4317"
	serverGuard   = "0.0.0.0:4317"
)

// image names the files the runtime image holds and how long the bootstrap waits for the guard and the worker.
type image struct {
	guard, node, worker, plans, entries string
	workerBase                          string
	tries                               int
	pause                               time.Duration
}

// imageFiles are the fixed paths baked into the runtime image.
func imageFiles() image {
	return image{
		guard: "/var/task/guard", node: "/var/task/node", worker: "/var/task/worker.mjs",
		plans: "/var/task/plans", entries: "/var/task/entries.json", workerBase: "http://127.0.0.1:4318",
		tries: 200, pause: 100 * time.Millisecond,
	}
}

// run starts the guard and the worker, says whether both came up, then serves: the Runtime API loop under Lambda, or
// the guard as a long-running server. It gives the process's exit code.
func run(ctx context.Context, getenv func(string) string, img image, log io.Writer) int {
	api, under := lambdart.Under(getenv)
	addr := guardAddr(getenv, under)
	guard := start(log, img.guard, guardArgs(getenv, img, addr)...)
	start(log, img.node, img.worker)
	guardUp := img.waitTCP(ctx, probeAddr(addr))
	version, workerUp := img.waitWorker(ctx)
	_, _ = fmt.Fprintf(log, "bootstrap: mode=%s guard up=%v, worker up=%v (node %s)\n",
		modeWord(under), guardUp, workerUp, version)
	if !under {
		return serve(guard, log)
	}
	err := lambdart.Loop{
		API: api, Guard: "http://" + probeAddr(addr), Fallback: answer(guardUp, workerUp, version),
	}.Run(ctx)
	_, _ = fmt.Fprintf(log, "bootstrap: the Runtime API loop ended: %v\n", err)
	return 1
}

// guardArgs runs the guard serving on the chosen address, in the mode BAORI_GUARD_MODE names, fakes when unset. A
// non-loopback address, how the server mode publishes a port, needs the guard's explicit --allow-remote, which the
// container boundary and the customer's front door gate; the Lambda loopback never carries it.
func guardArgs(getenv func(string) string, img image, addr string) []string {
	args := []string{
		"serve", "--store", "memory", "--addr", addr,
		"--worker", img.workerBase, "--plans", img.plans, "--entries", img.entries,
	}
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "127.0.0.1" {
		args = append(args, "--allow-remote")
	}
	if mode := getenv("BAORI_GUARD_MODE"); mode != "" {
		args = append(args, "--mode", mode)
	}
	return args
}

// guardAddr serves on the loopback under Lambda, and on every interface as a server so the published port reaches it.
func guardAddr(getenv func(string) string, under bool) string {
	if override := getenv("BAORI_GUARD_ADDR"); override != "" {
		return override
	}
	if under {
		return loopbackGuard
	}
	return serverGuard
}

// probeAddr dials the loopback even when the guard listens on every interface.
func probeAddr(addr string) string {
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "0.0.0.0" || host == "") {
		return net.JoinHostPort("127.0.0.1", port)
	}
	return addr
}

func modeWord(under bool) string {
	if under {
		return "lambda"
	}
	return "server"
}

// start runs a fixed file of the image beside the bootstrap, writing its output to the log; it gives nil when the
// file could not be started.
func start(log io.Writer, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...) //nolint:gosec,noctx // fixed paths baked into the image, alive with the process
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(log, "bootstrap: starting %s: %v\n", name, err)
		return nil
	}
	return cmd
}

// waitTCP says whether the address takes a connection within the image's tries.
func (img image) waitTCP(ctx context.Context, address string) bool {
	dialer := net.Dialer{Timeout: 200 * time.Millisecond}
	for range img.tries {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			_ = conn.Close()
			return true
		}
		img.rest(ctx)
	}
	return false
}

// rest waits the image's pause between tries, or until the context ends.
func (img image) rest(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(img.pause):
	}
}

// waitWorker gives the worker's Node version once it answers within the image's tries.
func (img image) waitWorker(ctx context.Context) (string, bool) {
	for range img.tries {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, img.workerBase+"/version", nil)
		if err != nil {
			return "", false
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			return strings.TrimSpace(string(body)), true
		}
		img.rest(ctx)
	}
	return "", false
}

// serve keeps the image up as a long-running server: it blocks on the guard so the container lives as long as the guard
// does, with the worker running beside it.
func serve(guard *exec.Cmd, log io.Writer) int {
	if guard == nil {
		_, _ = fmt.Fprintln(log, "bootstrap: the guard did not start")
		return 1
	}
	if err := guard.Wait(); err != nil {
		_, _ = fmt.Fprintf(log, "bootstrap: the guard exited: %v\n", err)
		return 1
	}
	return 0
}

// answer is the fixed answer an invocation that is not a function address request gets: whether the guard and the
// worker started, and the worker's Node version.
func answer(guardUp, workerUp bool, version string) []byte {
	return fmt.Appendf(nil, `{"guard":%q,"worker":%q,"node":%q,"answered":true}`,
		upWord(guardUp), upWord(workerUp), version)
}

func upWord(up bool) string {
	if up {
		return "started"
	}
	return "down"
}
