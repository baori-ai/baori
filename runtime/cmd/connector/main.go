// Command connector runs the outbound-only Egret control-plane connector on the server path. It enrols once with the
// single-use code and document key from its environment, syncs observed state read from the guard to Egret over HTTPS
// on the interval Egret sets with jitter, applies each signed reply through the apply pipeline and the Docker engine,
// and keeps the in-process server-path timers: it reads time through the engine clock seam and arms no outside wake.
// "connector health" is the container healthcheck against the loopback health endpoint.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Getenv, os.Stderr, egret.Serve))
}

func runMain(args []string, env func(string) string, stderr io.Writer,
	serve func(func(string) string, egret.Wire) error,
) int {
	if len(args) > 0 && args[0] == "health" {
		if err := health(context.Background(), or(env("BAORI_CONNECTOR_HEALTH_ADDR"), defaultHealthAddr)); err != nil {
			_, _ = fmt.Fprintln(stderr, "connector:", err)
			return 1
		}
		return 0
	}
	w := wiring{clock: scheduler.SystemClock{}, log: stderr, listen: listenTCP}
	if err := serve(env, w.wire); err != nil {
		_, _ = fmt.Fprintln(stderr, "connector: stopped:", err)
		return 1
	}
	return 0
}

func listenTCP(addr string) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
}
