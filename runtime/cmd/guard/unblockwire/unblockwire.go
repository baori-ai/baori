// Package unblockwire sets what Egret's applied settings and the store agents' licences do to the guard's runs: each
// new run takes the config version the connector applied (Settle), a store agent runs only on a licence that runs now
// and stops at its next checkpoint once it no longer does, an agent with an applied version starts at most its
// runs.max_per_day in a UTC day (AdmitPlan), and a run counted that could not be recorded is given back (Unadmit). A
// customer's own agent never reads a licence. It moved out of the guard command to keep serve.go small.
package unblockwire

import (
	"errors"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// NoConnectorDir is the warning a guard gives when it starts with no connector folder set.
const NoConnectorDir = "guard: " + settings.ConnectorDirSetting + " and " + settings.ConnectorStateSetting +
	" are not set, so the settings Egret applies and the daily run limit are off. Set " +
	settings.ConnectorDirSetting + " to the connector's folder, shared with this guard and writable by it."

// Inputs are what the guard hands: its settings, the environment it serves, whether it is a dev guard, its logger
// (nil logs nothing) and the one licence clock.
type Inputs struct {
	Env         func(string) string
	Environment string
	Dev         bool
	Logger      *slog.Logger
	Clock       *licence.Clock
}

// Apply sets the controls, Settle, AdmitPlan and Unadmit of o. With no connector folder set, no settings are laid
// over and no runs are counted, and a guard that is not a dev guard says so once as it starts.
func Apply(o engine.Options, in Inputs) engine.Options {
	runs := licence.RunsFrom(in.Env, in.Dev, in.Clock)
	o.Controls = control.WithRunStops(o.Controls, runs)
	admits := []func(*plan.Plan) error{runs.AdmitPlan}
	dir := settings.ConnectorDir(in.Env)
	if dir == "" && !in.Dev && in.Logger != nil {
		in.Logger.Warn(NoConnectorDir)
	}
	if dir != "" {
		applied := &settings.Store{Dir: dir}
		o.Settle = settledOf(settings.NewOverlay(in.Environment, applied).Settle)
		daily := &settings.Daily{Environment: in.Environment, Applied: applied, Dir: dir, Now: in.Clock.Now}
		admits = append(admits, daily.AdmitPlan)
		o.Unadmit = givenBack(daily, in.Clock.Now, in.Logger)
	}
	o.AdmitPlan = admitAll(admits...)
	return o
}

// givenBack gives back the day's count of a run admitted and then not recorded. A count that cannot be given back is
// logged and kept, so the day runs fewer runs, never more.
func givenBack(daily *settings.Daily, now func() time.Time, logger *slog.Logger) func(*plan.Plan) {
	return func(p *plan.Plan) {
		if err := daily.GiveBack(p.Agent, now()); err != nil && logger != nil {
			logger.Warn("guard: a run that did not start still counts toward today's runs", "agent", p.Agent,
				"error", err)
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

// admitAll admits a run only when every check admits it, asked in order; a licence or daily refusal is answered as a
// refusal with its plain next step.
func admitAll(admits ...func(*plan.Plan) error) func(*plan.Plan) error {
	return func(p *plan.Plan) error {
		for _, admit := range admits {
			err := admit(p)
			if errors.Is(err, licence.ErrRefused) || errors.Is(err, settings.ErrRunsPerDay) {
				return refusal{err}
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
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
