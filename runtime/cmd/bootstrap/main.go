// Command bootstrap is the entry of the Baori runtime image. It starts the Go guard and the pinned Node worker together
// and runs the image two ways. Under Lambda it runs the Runtime API loop of lambdart, which streams a function address
// request's answer from the guard and gives every other invocation a fixed answer saying both started. As a
// long-running server (no Runtime API, how Egret's compose file runs it) it waits for both to be up and then blocks on
// the guard, keeping the worker beside it.
package main

import (
	"context"
	"os"
)

func main() {
	os.Exit(run(context.Background(), os.Getenv, imageFiles(), os.Stderr))
}
