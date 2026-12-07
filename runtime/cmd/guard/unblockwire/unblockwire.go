// Package unblockwire sets what Egret's applied settings and the store agents' licences do to the guard's runs: each
// new run takes the config version the connector applied (Settle), a store agent runs only on a licence that runs now
// and stops at its next checkpoint once it no longer does, an agent with an applied version starts at most its
// runs.max_per_day in a UTC day (AdmitPlan), and the count spent on a run that could not be recorded is given back
// (Unadmit). A customer's own agent never reads a licence. The guard reads the applied versions from their own
// folder, mounted read-only, and keeps the day's count in its own state folder: it never sees the connector's folder.
// It moved out of the guard command to keep serve.go small.
package unblockwire

import (
	"errors"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// NoAppliedDir is the warning a guard gives when it starts with no applied settings folder set.
const NoAppliedDir = "guard: " + settings.AppliedDirSetting + " is not set, so the settings Egret applies and the " +
	"daily run limit are off. Set " + settings.AppliedDirSetting + " to the folder the connector writes " +
	settings.AppliedFile + " in, mounted read-only in this guard."

// NoStateDir is the warning a guard gives when it reads applied settings but has no state folder of its own set.
const NoStateDir = "guard: " + settings.GuardStateSetting + " is not set, so the day's run count is kept in memory " +
	"and starts again when the guard restarts. Set " + settings.GuardStateSetting + " to a folder of this guard's " +
	"own that it can write."

// Inputs are what the guard hands: its settings, the environment it serves, whether it is a dev guard, its logger
// (nil logs nothing) and the one licence clock.
type Inputs struct {
	Env         func(string) string
	Environment string
	Dev         bool
	Logger      *slog.Logger
	Clock       *licence.Clock
}

// Apply sets the controls, Settle, AdmitPlan and Unadmit of o. With no applied settings folder set, no settings are
// laid over and no runs are counted, and a guard that is not a dev guard says so once as it starts.
func Apply(o engine.Options, in Inputs) engine.Options {
	runs := licence.RunsFrom(in.Env, in.Dev, in.Clock)
	o.Controls = control.WithRunStops(o.Controls, runs)
	daily := dailyOf(in)
	if daily != nil {
		o.Settle = settledOf(settings.NewOverlay(in.Environment, daily.Applied).Settle)
		o.Unadmit = givenBack(daily, in.Logger)
	}
	o.AdmitPlan = admitAll(runs.AdmitPlan, daily)
	return o
}

// dailyOf is the day's count over the applied settings folder, kept in the guard's state folder, or nil when no
// applied settings folder is set.
func dailyOf(in Inputs) *settings.Daily {
	applied := in.Env(settings.AppliedDirSetting)
	if applied == "" {
		warn(in, NoAppliedDir)
		return nil
	}
	state := in.Env(settings.GuardStateSetting)
	if state == "" {
		warn(in, NoStateDir)
	}
	return &settings.Daily{
		Environment: in.Environment, Applied: &settings.Store{Dir: applied}, Dir: state, Now: in.Clock.Now,
	}
}

// warn logs the warning once as the guard starts, unless it is a dev guard.
func warn(in Inputs, warning string) {
	if !in.Dev && in.Logger != nil {
		in.Logger.Warn(warning)
	}
}

// givenBack gives back the count spent on a run admitted and then not recorded, by its token. A count that cannot be
// given back is logged and kept, so the day runs fewer runs, never more.
func givenBack(daily *settings.Daily, logger *slog.Logger) func(any) {
	return func(spent any) {
		token, ok := spent.(settings.DailyToken)
		if !ok {
			return
		}
		if err := daily.GiveBack(token); err != nil && logger != nil {
			logger.Warn("guard: a run that did not start still counts toward its day's runs", "agent", token.Agent,
				"day", token.Day, "error", err)
		}
	}
}

// settledOf answers a paused agent's new run as a refusal, not a fault.
func settledOf(settle func(*plan.Plan) (*plan.Plan, error)) func(*plan.Plan) (*plan.Plan, error) {
	return func(p *plan.Plan) (*plan.Plan, error) {
		settled, err := settle(p)
		if errors.Is(err, settings.ErrPaused) {
			return nil, refusal{err}
		}
		return settled, err
	}
}

// admitAll admits a run only when the licence check and then the day's count admit it, and gives the count's token
// when one was spent; a licence or daily refusal is answered as a refusal with its plain next step.
func admitAll(licensed func(*plan.Plan) error, daily *settings.Daily) func(*plan.Plan) (any, error) {
	return func(p *plan.Plan) (any, error) {
		if err := licensed(p); err != nil {
			return nil, refusalOf(err)
		}
		token, err := daily.AdmitPlan(p)
		if err != nil || token == (settings.DailyToken{}) {
			return nil, refusalOf(err)
		}
		return token, nil
	}
}

// refusalOf answers a licence or daily refusal as a refusal, any other error as it is.
func refusalOf(err error) error {
	if errors.Is(err, licence.ErrRefused) || errors.Is(err, settings.ErrRunsPerDay) {
		return refusal{err}
	}
	return err
}

// refusal is a run the settings or the licence refused: it reads as its plain next step and is answered 422, as
// engine.ErrRefused is, never as a fault.
type refusal struct{ error }

func (r refusal) Unwrap() []error { return []error{r.error, engine.ErrRefused} }

// WithLicences passes the --licences folder to the licence check as BAORI_LICENCE_DIR, over the setting; with no flag
// the settings are left as they are.
func WithLicences(env func(string) string, folder string) func(string) string {
	if folder == "" {
		return env
	}
	return func(name string) string {
		if name == licence.LicenceDir {
			return folder
		}
		return env(name)
	}
}
