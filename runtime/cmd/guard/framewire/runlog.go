package framewire

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/baori-ai/baori/runtime/internal/runlog"
)

// RunLogDir is the folder the guard writes the run log to (FR-7, FR-22), a volume it shares with the connector, which
// serves the signed read from it. Unset writes no run log.
const RunLogDir = "BAORI_RUN_LOG_DIR"

// runLogOf subscribes the run log writer to the hub and starts the sweep when RunLogDir is set: every finished step,
// tool result and run error of a run is cleaned and written for this runtime's environment, and runs older than 7
// days are deleted off the request path. The run log names the environment, so BAORI_ENVIRONMENT must be set too.
func runLogOf(in Inputs) error {
	dir := in.Env(RunLogDir)
	if dir == "" {
		return nil
	}
	environment := in.Env(PeersEnvironment)
	if environment == "" || in.Hub == nil || in.Store == nil {
		return missing(RunLogDir, PeersEnvironment)
	}
	now := in.Now
	if now == nil {
		now = time.Now
	}
	logger := in.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	ctx := in.Context
	if ctx == nil {
		ctx = context.Background()
	}
	store := &runlog.Store{Dir: filepath.Clean(dir), Now: now}
	writer := &runlog.Writer{Store: store, Environment: environment, Secrets: in.Secrets}
	recorder := runlog.NewRecorder(writer, in.Store, logger)
	in.Hub.Watch(recorder.Notified)
	go recorder.Run(ctx)
	sweeper := runlog.Sweeper{Store: store, Clock: sleeper{now: now}}
	go sweeper.Every(ctx, func(err error) {
		logger.Warn("the run log sweep could not delete every old run; check BAORI_RUN_LOG_DIR", slog.Any("error", err))
	})
	return nil
}

// sleeper is the guard's clock with a real sleep that ends with the context, for the sweep.
type sleeper struct {
	now func() time.Time
}

func (s sleeper) Now() time.Time { return s.now() }

func (sleeper) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // the context's own reason ends the loop
	case <-timer.C:
		return nil
	}
}
