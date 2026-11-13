package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// storeLine is the one JSON line `guard store` prints for doctor, so TypeScript never reads the store itself.
type storeLine struct {
	Kind string `json:"kind"`
	At   string `json:"at"`
	embedded.Health
}

// runStore prints the store the guard would run on: its kind, file path or connection name, schema version and health.
func runStore(ctx context.Context, args []string, out io.Writer, env func(string) string) error {
	var options serveOptions
	flags := flag.NewFlagSet("store", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.store, "store", embedded.DefaultPath, "the store file, or memory")
	flags.StringVar(&options.storeConfig, "store-config", ".baori/store.json", "the compiled store choice")
	flags.StringVar(&options.connections, "connections", ".baori/connections.json", "the compiled connections")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("guard store: %w, it takes --store, --store-config and --connections", err)
	}
	line, err := storeLineOf(ctx, options, env)
	if err != nil {
		return err
	}
	data, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("guard store: %w", err)
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
}

func storeLineOf(ctx context.Context, options serveOptions, env func(string) string) (storeLine, error) {
	if options.store == storeMemory {
		return storeLine{Kind: storeMemory, At: storeMemory, Health: embedded.Health{
			OK:     true,
			Reason: "nothing is kept across a restart",
		}}, nil
	}
	config, found, err := readStoreConfig(options.storeConfig)
	if err != nil {
		return storeLine{}, err
	}
	if !found {
		return storeLine{Kind: embedded.Name, At: options.store, Health: embedded.Inspect(ctx, options.store)}, nil
	}
	line := storeLine{Kind: postgres.Name, At: config.Connection}
	table, _ := connections.Load(options.connections)
	s := serving{options: options, env: env}
	address, err := postgresURL(s, table, config.Connection)
	if err == nil {
		line.Version, line.Current, err = postgres.Version(ctx, config.Connection, address)
	}
	line.OK = err == nil
	line.Reason = reasonOf(err)
	return line, nil
}

func reasonOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
