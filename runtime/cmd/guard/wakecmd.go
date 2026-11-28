package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// runWake is guard wake, the target an outside scheduler runs: it reads one wake, wires the guard as serve does without
// listening, handles the wake, waits for the runs it moved and exits; non-zero when the wake was refused or failed.
func runWake(ctx context.Context, args []string, in io.Reader, logger *slog.Logger) error {
	options, err := parseCommand(wakeCommandName, append([]string{"--wakes=" + wakesModeOf(osEnv)}, args...))
	if err != nil {
		return err
	}
	stop, unwire := jobStop(osEnv)
	defer unwire()
	s := serving{options: options, logger: logger, clock: guardclock.Guard(), stop: stop}
	if options.due {
		_, err = handleWake(ctx, s, wakes.Wake{})
		return err
	}
	payload := []byte(options.wake)
	if options.wake == "" {
		payload, err = io.ReadAll(io.LimitReader(in, wakeInputLimit))
		if err != nil {
			return fmt.Errorf("guard wake: reading the wake: %w", err)
		}
	}
	if options.wakes != wakesEventBridge && options.wakes != wakesHeld {
		return errors.New("guard wake runs under --wakes eventbridge only, or held on a cloud install, as its wakes " +
			"come from outside the guard")
	}
	wake, err := wakes.Parse(payload)
	if err != nil {
		logger.Error("wake handled", slog.String("outcome", wakes.OutcomeRefused), slog.String("error", err.Error()))
		return fmt.Errorf("guard wake: %w", err)
	}
	_, err = handleWake(ctx, s, wake)
	return err
}

// handleWake refuses --wakes eventbridge off the Postgres store, then handles one wake.
func handleWake(ctx context.Context, s serving, wake wakes.Wake) (string, error) {
	s.waking = true
	if err := checkWakesStore(s); err != nil {
		return wakes.OutcomeFailed, err
	}
	return handleChecked(ctx, s, wake)
}

// handleChecked wires the guard and handles one wake, as guard wake does.
func handleChecked(ctx context.Context, s serving, wake wakes.Wake) (string, error) {
	s.waking = true
	opened, e, api, err := start(ctx, &s)
	if err != nil {
		return wakes.OutcomeFailed, err
	}
	s.holder = holderOf(s)
	stopped := false
	defer func() {
		finish := func() {
			e.Close()
			_ = opened.Close()
		}
		switch {
		case !stopped:
			finish()
		case s.left != nil:
			s.left(opened.Store, func() {
				e.Wait()
				finish()
			})
		}
	}()
	if err := startSlowTools(s, e, api); err != nil {
		return wakes.OutcomeFailed, err
	}
	handler := handlerOf(s, e, api)
	outcome, stopped, err := inExecution(ctx, s, wake, func(ctx context.Context) (string, error) {
		if s.options.due {
			err := tickHeld(ctx, s, handler.Handle)
			waitOrStop(ctx, e)
			return wakes.OutcomeSwept, err
		}
		outcome, err := handler.Handle(ctx, wake)
		waitOrStop(ctx, e)
		if err != nil {
			return outcome, fmt.Errorf("%w: %s: %w", errWakeRefused, outcome, err)
		}
		return outcome, nil
	})
	return outcome, err
}
