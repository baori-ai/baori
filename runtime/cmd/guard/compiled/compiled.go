// Package compiled reads what the guard starts on from the build: the connections and connector tools files, the
// lanes setting, the slice policy, and whether the worker answers.
package compiled

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
)

// healthTimeout is how long the guard waits for the worker to answer its health check.
const healthTimeout = 2 * time.Second

// lanesSeed draws the order shuffled lanes start in. It is fixed, so a scale run that fails fails again.
const lanesSeed = 17

// Connections reads the compiled connections, or holds none and says so on a live guard: a live tool step then
// reaches nothing.
func Connections(path string, live bool, logger *slog.Logger) *connections.Table {
	table, err := connections.Load(path)
	if err != nil && live {
		logger.Warn("no connection reaches any host, as the connections file cannot be read: run baori build",
			slog.Any("error", err))
		return nil
	}
	return table
}

// Tools reads the compiled connector tools, or holds none and says so on a live guard: a live connector tool then
// never runs.
func Tools(path string, live bool, logger *slog.Logger) *connections.Tools {
	table, err := connections.LoadTools(path)
	if err != nil && live {
		logger.Warn("no connector tool runs, as the tools file cannot be read: run baori build",
			slog.Any("error", err))
		return nil
	}
	return table
}

// Lanes is the lanes setting of the name given: policy, in-order or shuffled.
func Lanes(name string) (slice.Lanes, error) {
	return slice.LanesNamed(name, lanesSeed)
}

// Dials reads the slice policy file of the runtime image and logs the pace every run is held to, and where it came
// from. A file that cannot be used stops the start.
func Dials(path string, logger *slog.Logger) (slice.Standard, error) {
	dials, err := slice.ReadDials(path)
	if err != nil {
		return dials, err
	}
	logger.Info("the slice policy is in force", slog.String("file", path), slog.Int("lanes", dials.Lanes),
		slog.Duration("checkpoint", dials.Every), slog.Duration("slice", dials.Slice))
	return dials, nil
}

// Worker is the worker as its health check sees it.
type Worker interface {
	Health(ctx context.Context) error
}

// CheckWorker says in the log when the worker does not answer, as steps fail until it does.
func CheckWorker(ctx context.Context, client Worker, address string, logger *slog.Logger) {
	bounded, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	if err := client.Health(bounded); err != nil {
		logger.Warn("the worker does not answer, steps will fail until it does",
			slog.String("worker", address), slog.Any("error", err))
	}
}

// Plans is the compiled plans the guard serves, read again from their folder.
type Plans interface {
	Reload() error
}

// Reloaded reads the compiled plans, saying a plan that cannot be read is why the guard does not start.
func Reloaded(plans Plans) error {
	if err := plans.Reload(); err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	return nil
}
