package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

const version = "0.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("baori guard %s: name a command, `guard serve` or `guard version`", version)
	}
	switch args[0] {
	case "version":
		fmt.Println("baori guard " + version)
		return nil
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return runServe(ctx, args[1:])
	default:
		return fmt.Errorf("baori guard %s: %q is not a command, use `guard serve` or `guard version`", version, args[0])
	}
}
