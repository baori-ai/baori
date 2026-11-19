// Package storewire holds what the guard wires around the store it keeps: the check that a store file is never
// committed, the background fill of older runs, the trace export and the checkpoint book of loops.
package storewire

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"
	"github.com/baori-ai/baori/runtime/internal/telemetry"
)

// DriverOTLP is the built-in driver of the one trace collector a project may declare.
const DriverOTLP = "otlp"

// fillBatch is how many runs stored before version 6 one fill transaction reads.
const fillBatch = 200

// CheckIgnored refuses a store file in a project whose folder the project's .gitignore does not list, so the file is
// never committed. The project is the folder above the store's folder, when it holds a .gitignore or a package.json.
func CheckIgnored(path string) error {
	folder := filepath.Dir(filepath.Clean(path))
	root, name := filepath.Dir(folder), filepath.Base(folder)
	data, err := os.ReadFile(filepath.Clean(filepath.Join(root, ".gitignore")))
	if err != nil && !isFile(filepath.Join(root, "package.json")) {
		return nil
	}
	allowed := []string{name, name + "/", "/" + name, "/" + name + "/", name + "/*", "/" + name + "/*"}
	for line := range strings.SplitSeq(string(data), "\n") {
		if slices.Contains(allowed, strings.TrimSpace(line)) {
			return nil
		}
	}
	return fmt.Errorf("guard serve: %s/ is not in .gitignore, so the store file %s could be committed; "+
		"add the line %s/ to .gitignore, or run baori build, which adds it", name, path, name)
}

func isFile(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Exporting wraps the store so each run that ends is exported as a trace, when the connections declare an otlp
// connection; with none the store is returned as it is, and no socket is opened. The collector's headers are read from
// the guard's environment once, and every send crosses the connection's fence to its one declared host and port.
func Exporting(
	env func(string) string, logger *slog.Logger, table *connections.Table, held store.Store, fence connections.Fence,
) store.Store {
	if table == nil {
		return held
	}
	for _, name := range slices.Sorted(maps.Keys(table.Connections)) {
		connection := table.Connections[name]
		address, _ := connection.Settings["url"].(string)
		parsed, err := url.Parse(address)
		if connection.Driver != DriverOTLP || err != nil || parsed.Host == "" {
			continue
		}
		headers := map[string]string{}
		for _, read := range connection.Env {
			if header, ok := strings.CutPrefix(read.Setting, "headers."); ok {
				headers[header] = env(read.Key)
			}
		}
		network := table.Exact(name, fence, 1<<16, connections.ServerOf(parsed, true))
		logger.Info("the guard exports each run's trace", slog.String("connection", name))
		return telemetry.Wrap(held, telemetry.Collector{
			Connection: name, URL: address, Headers: headers, Network: network,
		}, logger)
	}
	return held
}

// FillRuns fills, in the background and batch by batch, the search columns of runs stored before version 6. It
// resumes after a restart, since a filled run is marked, and holds no lock longer than one run's write.
func FillRuns(ctx context.Context, logger *slog.Logger, held store.Store) {
	filler, ok := held.(interface {
		FillRuns(ctx context.Context, batch int) (int, error)
	})
	if !ok {
		return
	}
	fill := func() bool {
		filled, err := filler.FillRuns(ctx, fillBatch)
		if err != nil {
			logger.Warn("the run search fill stopped, and starts again with the guard", slog.String("error", err.Error()))
		}
		return err == nil && filled > 0
	}
	if !fill() {
		return
	}
	go func() {
		more := true
		for more && ctx.Err() == nil {
			more = fill()
		}
	}()
}

// LoopsOf opens the checkpoint book with the store: its loop tables on the embedded file and Postgres, and a book in
// this process on --store memory.
func LoopsOf(held store.Store) checkpoints.Book {
	if tables, ok := held.(interface{ Checkpoints() *looptable.Table }); ok {
		return tables.Checkpoints()
	}
	return checkpoints.NewInside()
}
