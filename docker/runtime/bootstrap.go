// Command bootstrap is the custom runtime of the Baori runtime image. It starts the Go guard and the pinned Node
// worker together and runs the image two ways from one entry. Under Lambda (AWS_LAMBDA_RUNTIME_API set) it drives the
// Lambda Runtime Interface loop, reading each invocation and answering it with an explicit signal that both the guard
// and the worker started. As a long-running server (the variable unset, how Egret's compose file runs it) it waits for
// both to be up and then blocks on the guard, keeping the worker beside it. It uses the standard library alone.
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
	loopbackGuard = "127.0.0.1:4317"
	serverGuard   = "0.0.0.0:4317"
	workerBase    = "http://127.0.0.1:4318"
)

func main() {
	api := os.Getenv("AWS_LAMBDA_RUNTIME_API")
	addr := guardAddr(api)
	guard := start("/var/task/guard", guardArgs(addr)...)
	start("/var/task/node", "/var/task/worker.mjs")
	guardUp := waitTCP(probeAddr(addr))
	version, workerUp := waitWorker()
	fmt.Fprintf(os.Stderr, "bootstrap: mode=%s guard up=%v, worker up=%v (node %s)\n",
		modeWord(api), guardUp, workerUp, version)
	if api == "" {
		serve(guard)
		return
	}
	loop(api, guardUp, workerUp, version)
}

// guardArgs runs the guard serving on the chosen address, in the mode BAORI_GUARD_MODE names, fakes when unset. A non-loopback address, how the server
// mode publishes a port, needs the guard's explicit --allow-remote, which the container boundary and
// the customer's front door gate; the Lambda loopback never carries it.
func guardArgs(addr string) []string {
	args := []string{
		"serve", "--store", "memory", "--addr", addr,
		"--worker", workerBase, "--plans", "/var/task/plans", "--entries", "/var/task/entries.json",
	}
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "127.0.0.1" {
		args = append(args, "--allow-remote")
	}
	if mode := os.Getenv("BAORI_GUARD_MODE"); mode != "" {
		args = append(args, "--mode", mode)
	}
	return args
}

// guardAddr serves on the loopback under Lambda, and on every interface as a server so the published port reaches it.
func guardAddr(api string) string {
	if override := os.Getenv("BAORI_GUARD_ADDR"); override != "" {
		return override
	}
	if api == "" {
		return serverGuard
	}
	return loopbackGuard
}

// probeAddr dials the loopback even when the guard listens on every interface.
func probeAddr(addr string) string {
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "0.0.0.0" || host == "") {
		return net.JoinHostPort("127.0.0.1", port)
	}
	return addr
}

func modeWord(api string) string {
	if api == "" {
		return "server"
	}
	return "lambda"
}

func start(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...) //nolint:gosec // fixed paths baked into the image
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: starting %s: %v\n", name, err)
	}
	return cmd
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

// serve keeps the image up as a long-running server: it blocks on the guard so the container lives as long as the guard
// does, with the worker running beside it.
func serve(guard *exec.Cmd) {
	if guard == nil {
		fmt.Fprintln(os.Stderr, "bootstrap: the guard did not start")
		os.Exit(1)
	}
	if err := guard.Wait(); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: the guard exited: %v\n", err)
		os.Exit(1)
	}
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
