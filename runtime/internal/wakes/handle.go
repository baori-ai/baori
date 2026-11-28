package wakes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The outcomes of one wake. Refused and failed are the two an outside scheduler should retry or report.
const (
	OutcomeSwept     = "swept"
	OutcomeStarted   = "started"
	OutcomeOverlap   = "overlap"
	OutcomeMissed    = "missed"
	OutcomeDuplicate = "duplicate"
	OutcomeCancelled = "cancelled"
	OutcomeRefused   = "refused"
	OutcomeFailed    = "failed"
)

// ClaimScope is the repeat scope a route wake claims its route and time under.
const ClaimScope = "wake"

// ClaimKept is how long a route wake's claim holds its route and time.
const ClaimKept = 48 * time.Hour

// AheadLimit is the furthest ahead of the guard's clock a route wake's time may be.
const AheadLimit = 2 * time.Minute

// Sweeper settles every approval and parked run from the store: the engine's ExpireDue.
type Sweeper interface {
	ExpireDue() error
}

// Reminder runs the check-back reminder of one step attempt from a keyed read of that step alone.
type Reminder interface {
	Remind(key StepKey) error
}

// Claims is the store's once-only claim of a key.
type Claims interface {
	ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error)
	ForgetRepeat(scope, key string, lease time.Time) error
}

// Folders removes the run folders whose retention period has passed: runfolder/retention's Sweep.
type Folders interface {
	Run(ctx context.Context) ([]string, error)
}

// Handler is what the guard does for one wake.
type Handler struct {
	Sweep Sweeper
	// Folders is the run folder cleanup the daily sweep runs after it settles the store; nil keeps every folder.
	Folders   Folders
	Starter   scheduler.Starter
	Claims    Claims
	Scheduler Scheduler
	Now       func() time.Time
	Logger    *slog.Logger
	// Table reads the entries file the routes come from, so a wake cancels its schedule only when a table that was
	// read lacks its route.
	Table func() (*entries.Table, error)
	// Keyed runs a sweep wake whose name starts with one of its prefixes from that name alone, as a delivery wake
	// under DeliverPrefix is; the longest matching prefix wins. Nil, or no matching prefix, settles the store as
	// before.
	Keyed map[string]func(ctx context.Context, name string) error
}

// Handle does one wake and gives its outcome. An error comes only with refused or failed.
func (h Handler) Handle(ctx context.Context, wake Wake) (string, error) {
	route, outcome, err := h.handle(ctx, wake)
	level := slog.LevelInfo
	if err != nil {
		level = slog.LevelError
	}
	attrs := []slog.Attr{
		slog.String("kind", wake.Kind), slog.String("wake", wake.Name), slog.String("route", route),
		slog.String("at", wake.At.UTC().Format(time.RFC3339)), slog.String("outcome", outcome),
	}
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}
	h.Logger.LogAttrs(ctx, level, "wake handled", attrs...)
	return outcome, err
}

func (h Handler) handle(ctx context.Context, wake Wake) (string, string, error) {
	if wake.Kind == KindSweep {
		return h.sweep(ctx, wake)
	}
	if wake.Kind != KindRoute || !strings.HasPrefix(wake.Name, RoutePrefix) {
		return "", OutcomeRefused, fmt.Errorf("%w: a %s wake named %s is not a route wake", errWake, wake.Kind, wake.Name)
	}
	route, found, err := h.find(wake.Name)
	if err != nil {
		return strings.TrimSpace(route.Kind + " " + route.Address), OutcomeFailed, err
	}
	if !found {
		if err := h.Scheduler.Cancel(ctx, wake); err != nil {
			return "", OutcomeFailed, fmt.Errorf("the wake of a removed route was not cancelled: %w", err)
		}
		return "", OutcomeCancelled, nil
	}
	outcome, err := h.fire(route, wake.At)
	return route.Kind + " " + route.Address, outcome, err
}

// sweep settles the store, or runs the one reminder a check-back wake names by its step key alone.
func (h Handler) sweep(ctx context.Context, wake Wake) (string, string, error) {
	if reminder, ok := h.Sweep.(Reminder); ok && wake.Step != nil {
		if err := reminder.Remind(*wake.Step); err != nil {
			return "", OutcomeFailed, fmt.Errorf("the reminder failed: %w", err)
		}
		return "", OutcomeSwept, nil
	}
	if run := h.keyed(wake.Name); run != nil {
		if err := run(ctx, wake.Name); err != nil {
			return "", OutcomeFailed, fmt.Errorf("the keyed wake %s failed: %w", wake.Name, err)
		}
		return "", OutcomeSwept, nil
	}
	if err := h.Sweep.ExpireDue(); err != nil {
		return "", OutcomeFailed, fmt.Errorf("the sweep failed: %w", err)
	}
	if h.Folders != nil {
		if _, err := h.Folders.Run(ctx); err != nil {
			return "", OutcomeFailed, fmt.Errorf("the run folder cleanup failed: %w", err)
		}
	}
	return "", OutcomeSwept, nil
}

// keyed gives the keyed handler whose prefix is the longest that starts name, nil when none does.
func (h Handler) keyed(name string) func(ctx context.Context, name string) error {
	best := ""
	for prefix := range h.Keyed {
		if strings.HasPrefix(name, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best == "" {
		return nil
	}
	return h.Keyed[best]
}

// find gives the route a wake names. The wake fails, and nothing is cancelled, when the entries cannot be read or
// name a route this guard cannot fire, as a sync route is when it keeps no knowledge store to sync into.
func (h Handler) find(name string) (entries.Route, bool, error) {
	table, err := h.Table()
	if err != nil {
		return entries.Route{}, false, fmt.Errorf("the entries cannot be read, so the wake %s is not cancelled: %w",
			name, err)
	}
	if route, ok := named(h.Starter.Routes(), name); ok {
		return route, true, nil
	}
	if route, ok := named(append(table.OfKind(entries.KindSchedule), table.OfKind(entries.KindSync)...), name); ok {
		return route, false, fmt.Errorf("%s %s is routed, but this guard cannot fire it, as it keeps no knowledge "+
			"store to sync into, so the wake %s is not cancelled", route.Kind, route.Address, name)
	}
	return entries.Route{}, false, nil
}

func named(routes []entries.Route, name string) (entries.Route, bool) {
	for _, route := range routes {
		if route.Schedule != nil && RouteName(route) == name {
			return route, true
		}
	}
	return entries.Route{}, false
}

// fire refuses a time off the route's cadence or too far ahead, claims the route and time once, then records a time
// more than one cadence late as missed, one whose run before is still going as an overlap, or starts it.
func (h Handler) fire(route entries.Route, at time.Time) (string, error) {
	now := h.Now()
	if !scheduler.Next(*route.Schedule, at.Add(-time.Second)).Equal(at) || at.After(now.Add(AheadLimit)) {
		return OutcomeRefused, fmt.Errorf("%w: %s is not a time of %s within %s of now", errWake,
			at.UTC().Format(time.RFC3339), route.Address, AheadLimit)
	}
	claim := store.Repeat{
		Scope: ClaimScope, Key: RouteName(route) + "@" + at.UTC().Format(time.RFC3339), Expires: now.Add(ClaimKept),
	}
	_, claimed, err := h.Claims.ClaimRepeat(claim, now)
	switch {
	case err != nil:
		return OutcomeFailed, fmt.Errorf("claiming the wake: %w", err)
	case !claimed:
		return OutcomeDuplicate, nil
	case !now.Before(scheduler.Next(*route.Schedule, at)):
		h.Starter.Skip(route, at, scheduler.Missed)
		return OutcomeMissed, nil
	case h.Starter.StillGoing(route):
		h.Starter.Skip(route, at, scheduler.Overlap)
		return OutcomeOverlap, nil
	}
	if err := h.Starter.StartScheduled(route); err != nil {
		forgot := h.Claims.ForgetRepeat(ClaimScope, claim.Key, claim.Expires)
		return OutcomeFailed, errors.Join(fmt.Errorf("starting the route: %w", err), forgot)
	}
	return OutcomeStarted, nil
}

// ArmRoutes arms a repeating wake for every schedule and sync route and the daily sweep. Each failure is logged with
// the route and the wake's name, and all of them are given back.
func ArmRoutes(ctx context.Context, armer Scheduler, routes []entries.Route, logger *slog.Logger) error {
	daily, cadence := Daily()
	found := []error{}
	if err := armer.Repeat(ctx, daily, cadence); err != nil {
		logger.Error("wake not armed", slog.String("wake", daily.Name), slog.Any("error", err))
		found = append(found, fmt.Errorf("the daily sweep wake %s was not armed: %w", daily.Name, err))
	}
	for _, route := range routes {
		if route.Schedule == nil {
			continue
		}
		wake := Wake{Kind: KindRoute, Name: RouteName(route)}
		if err := armer.Repeat(ctx, wake, *route.Schedule); err != nil {
			logger.Error("wake not armed", slog.String("route", route.Kind+" "+route.Address),
				slog.String("wake", wake.Name), slog.Any("error", err))
			found = append(found, fmt.Errorf("the wake %s of %s %s was not armed: %w", wake.Name, route.Kind,
				route.Address, err))
		}
	}
	return errors.Join(found...)
}
