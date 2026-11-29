// Command bootstrap is the entry of the Baori runtime image. It starts the Go guard and the pinned Node worker together
// and runs the image two ways. Under Lambda it runs the Runtime API loop of lambdart, which streams a function address
// request's answer from the guard and gives every other invocation a fixed answer saying both started. As a
// long-running server (no Runtime API, how Egret's compose file runs it) it waits for both to be up and then blocks on
// the guard, keeping the worker beside it. A cloud job sets the container command to the bootstrap and passes the
// guard's arguments after it: wake runs one guard wake beside the worker, and serve runs the server.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) > 1 {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM)
		os.Exit(pass(context.Background(), os.Getenv, imageFiles(), os.Stderr, os.Args[1:], stop))
	}
	os.Exit(run(context.Background(), os.Getenv, imageFiles(), os.Stderr))
}
