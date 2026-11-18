package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/registration"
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
		return fmt.Errorf("baori guard %s: name a command, `guard serve`, `guard store`, `guard tools`, "+
			"`guard webhooks`, `guard mcp` or `guard version`", version)
	}
	switch args[0] {
	case "version":
		fmt.Println("baori guard " + version)
		return nil
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return runServe(ctx, args[1:])
	case "store":
		return runStore(context.Background(), args[1:], os.Stdout, osEnv)
	case "tools":
		return runTools(args[1:], os.Stdout)
	case "webhooks":
		return registration.Run(context.Background(), args[1:], os.Stdout, osEnv, connections.Fence{})
	case "mcp":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return runMCP(ctx, args[1:], mcpStreams{in: os.Stdin, out: os.Stdout, log: os.Stderr, env: osEnv})
	default:
		return fmt.Errorf("baori guard %s: %q is not a command, "+
			"use `guard serve`, `guard store`, `guard tools`, `guard webhooks`, `guard mcp` or `guard version`",
			version, args[0])
	}
}
