// Command connector runs the outbound-only Egret control-plane connector on the server path. It enrols once with the
// single-use code and document key from its environment, syncs observed state read from the guard to Egret over HTTPS
// on the interval Egret sets with jitter, applies each signed reply through the apply pipeline and the Docker engine,
// and keeps the in-process server-path timers: it reads time through the engine clock seam and arms no outside wake.
// Local subcommands: "connector health" is the container healthcheck against the loopback health endpoint;
// "connector break-glass <policy file> <bundle file>" runs break glass on this server; "connector builder-proxy" is
// the egress proxy of a build's sandbox.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/baori-ai/baori/runtime/cmd/guard/cryptowire"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Getenv, os.Stderr, egret.Serve))
}

func runMain(args []string, env func(string) string, stderr io.Writer,
	serve func(func(string) string, egret.Wire) error,
) int {
	if len(args) > 0 {
		if command, ok := commands()[args[0]]; ok {
			return runLocal(command, local{args: args[1:], env: env, out: stderr, clock: scheduler.SystemClock{}})
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	crypto, err := startCrypto(ctx, env)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "connector: stopped:", err)
		return 1
	}
	sweeps := &sync.WaitGroup{}
	w := wiring{
		clock: scheduler.SystemClock{}, log: stderr, listen: listenTCP, environ: os.Environ, ctx: ctx, sweeps: sweeps,
		crypto: crypto,
	}
	err = serve(env, w.wire)
	cancel()
	sweeps.Wait()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "connector: stopped:", err)
		return 1
	}
	return 0
}

// commands are the local subcommands by name.
func commands() map[string]func(context.Context, local) error {
	return map[string]func(context.Context, local) error{
		commandHealth: func(ctx context.Context, run local) error {
			return health(ctx, or(run.env("BAORI_CONNECTOR_HEALTH_ADDR"), defaultHealthAddr))
		},
		commandBreakGlass: breakGlass,
		commandProxy:      builderProxy,
		commandPasskey:    passkeyCode,
	}
}

// startCrypto refuses, before anything listens, a GODEBUG setting that turns off the suite's key exchange, then
// starts the connector's cryptography: the suite, the agreement recorder and the key store beside its state file.
func startCrypto(ctx context.Context, env func(string) string) (*cryptowire.Wired, error) {
	if err := cryptowire.Check(env); err != nil {
		return nil, err
	}
	return cryptowire.Start(ctx, cryptowire.Config{Env: env, StateDir: cryptoStateDir(env("BAORI_CONNECTOR_STATE"))})
}

// cryptoStateDir is crypto/ beside the connector's state file; none keeps agreements and keys in memory.
func cryptoStateDir(state string) string {
	if state == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Clean(state)), "crypto")
}

func runLocal(command func(context.Context, local) error, run local) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := command(ctx, run); err != nil {
		_, _ = fmt.Fprintln(run.out, "connector:", err)
		return 1
	}
	return 0
}

func listenTCP(addr string) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
}
