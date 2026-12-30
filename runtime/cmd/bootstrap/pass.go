package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
)

// The guard commands a job's arguments may name. A cloud job sets the container command to the bootstrap and passes
// the guard's own arguments after it, as held.DueArgs() and the run job's wake do.
const (
	passWake  = "wake"
	passServe = "serve"
)

// exitRefused is the exit code of arguments the bootstrap does not pass on.
const exitRefused = 2

// pass runs the image for a job's arguments. For wake it starts the worker, waits for it, then runs the guard's wake
// command on the image's store, plans, entries and worker with the job's own flags after them, and gives its exit
// code; a stop signal is handed to the guard, which saves its run and arms the continue wake. For serve it runs the
// image as a long-running server with any further flags given to guard serve. Anything else is refused.
func pass(ctx context.Context, getenv func(string) string, img image, log io.Writer, args []string,
	stop <-chan os.Signal,
) int {
	switch args[0] {
	case passServe:
		return serveWith(ctx, getenv, img, log, args[1:])
	case passWake:
		return wakeOnce(ctx, getenv, img, log, args[1:], stop)
	}
	_, _ = fmt.Fprintf(log, "bootstrap: %q is not a guard command this image passes on; give wake or serve, or no "+
		"argument to run as the image does by default\n", args[0])
	return exitRefused
}

// wakeOnce checks the console and worker port settings and starts the worker as a serve does, then runs one guard
// wake with the job's flags, handing a stop signal on to it.
func wakeOnce(ctx context.Context, getenv func(string) string, img image, log io.Writer, flags []string,
	stop <-chan os.Signal,
) int {
	img, err := bringUpWorker(ctx, getenv, img, log)
	if err != nil {
		_, _ = fmt.Fprintln(log, err)
		return exitRefused
	}
	version, workerUp := img.waitWorker(ctx)
	_, _ = fmt.Fprintf(log, "bootstrap: mode=job worker up=%v (node %s)\n", workerUp, version)
	args := withPace(append(wakeFlags(imageArgs(getenv, img, guardAddr(getenv, false))), flags...), img)
	cmd := exec.CommandContext(ctx, img.guard, args...) //nolint:gosec // fixed image path, flags from the job
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(log, "bootstrap: starting %s: %v\n", img.guard, err)
		return 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return exitOf(err)
	case signal := <-stop:
		_, _ = fmt.Fprintf(log, "bootstrap: passing the stop signal %v to the guard\n", signal)
		_ = cmd.Process.Signal(signal)
	}
	return exitOf(<-done)
}

// exitOf is the bootstrap's exit code for the guard's end: the guard's own code, and 1 when a signal ended it.
func exitOf(err error) int {
	var exited *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exited) && exited.ExitCode() > 0:
		return exited.ExitCode()
	}
	return 1
}

// serveWith runs the image as a long-running server, the extra flags given to guard serve.
func serveWith(ctx context.Context, getenv func(string) string, img image, log io.Writer, flags []string) int {
	img.extra = slices.Clone(flags)
	return run(ctx, func(key string) string {
		if key == keyRuntimeAPI {
			return ""
		}
		return getenv(key)
	}, img, log)
}
