package wakes

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// The attempts and the backoff of arming one wake from the engine.
const (
	ArmAttempts = 3
	armBackoff  = 200 * time.Millisecond
	armCeiling  = 2 * time.Second
)

// Arming is what arms an approval's or a parked run's one-time wakes: the scheduler, the wait between attempts and
// the log that names a wake that was not armed.
type Arming struct {
	Scheduler Scheduler
	Sleep     func(ctx context.Context, d time.Duration) error
	Logger    *slog.Logger
}

// Arm arms each wake in up to three attempts with a bounded backoff. A wake still not armed is logged at error level as
// `wake not armed` with the owner, its name, the driver's status and error code; the daily sweep wake backstops it.
func (a Arming) Arm(ctx context.Context, owner slog.Attr, found ...Wake) {
	for _, wake := range found {
		if err := a.ArmOne(ctx, wake); err != nil {
			status, code := 0, ""
			var refusal *Refusal
			if errors.As(err, &refusal) {
				status, code = refusal.Status, refusal.Code
			}
			a.Logger.LogAttrs(ctx, slog.LevelError, "wake not armed", owner, slog.String("wake", wake.Name),
				slog.Int("status", status), slog.String("code", code), slog.String("error", err.Error()))
		}
	}
}

// ArmOne arms one wake in up to three attempts with the same bounded backoff and gives the last error, logging
// nothing, for a caller that records a wake it could not arm itself.
func (a Arming) ArmOne(ctx context.Context, wake Wake) error {
	wait := armBackoff
	var err error
	for attempt := 1; ; attempt++ {
		if err = a.Scheduler.Once(ctx, wake); err == nil || attempt == ArmAttempts {
			return err
		}
		if slept := a.Sleep(ctx, wait); slept != nil {
			return errors.Join(err, slept)
		}
		wait = min(2*wait, armCeiling)
	}
}
