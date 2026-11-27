// Package licence is the licence check of a store agent (I34, AF-D169). Each store agent carries its own licence
// document, a DSSE envelope signed by that agent's own Eliyce licence key, whose public half keys.json holds. A licence
// lasts at most 30 days, is renewed weekly and follows the Egret account on one clock: open and problem run, closed
// stops, day 30 stops with no grace, and a missed renewal shows a notice until then. The check fails closed and can
// only stop an agent, never start one. Only store agents read a licence; the customer's own agents never do. The
// allowance for development applies only under baori dev; a running guard, baori ship and baori deploy never get it.
package licence

import (
	"context"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Mode is where the check runs.
type Mode string

// The places a check runs. Only ModeDev allows a store agent without a licence.
const (
	ModeGuard  Mode = "guard"
	ModeShip   Mode = "ship"
	ModeDeploy Mode = "deploy"
	ModeDev    Mode = "dev"
)

// Momo is the first store agent's name, as keys.json and its licence name it.
const Momo = "momo"

// Source gives the licence envelope held for a store agent, and false when none is held.
type Source interface {
	Licence(ctx context.Context, agent string) ([]byte, bool, error)
}

// Checker is the licence check of one store agent over a licence source, run in one mode.
type Checker struct {
	Agent  string
	Keys   KeyFile
	Source Source
	Mode   Mode
}

var _ learning.Entitlement = Checker{}

// Check decides the licence now. A source that cannot answer, or holds none, refuses as licence_missing. Under
// ModeDev anything that would refuse is allowed with the reason dev; in every other mode the refusal stands.
func (c Checker) Check(ctx context.Context, now time.Time) Verdict {
	verdict := c.verdict(ctx, now)
	if !verdict.Run && c.Mode == ModeDev {
		return Verdict{Run: true, Reason: learning.GrantDev}
	}
	return verdict
}

func (c Checker) verdict(ctx context.Context, now time.Time) Verdict {
	if _, ok := c.Keys.key(c.Agent); !ok {
		return refused(ReasonKeyUnset)
	}
	if c.Source == nil {
		return refused(ReasonMissing)
	}
	envelope, found, err := c.Source.Licence(ctx, c.Agent)
	if err != nil || !found {
		return refused(ReasonMissing)
	}
	return Verify(c.Keys, c.Agent, envelope, now)
}

// Momo is the check as learning asks it, for the checker's store agent.
func (c Checker) Momo(ctx context.Context, now time.Time) learning.Grant {
	return c.Check(ctx, now).Grant()
}

// For is a store agent's licence check as a guard runs it: over the licences the settings name, with the keys
// compiled in, in ModeDev only when the guard was started under baori dev and in ModeGuard otherwise. It is false for
// an agent keys.json does not list: the customer's own agents never read a licence.
func For(agent string, env func(string) string, dev bool) (Checker, bool) {
	keys := keysOf(env)
	if !slices.Contains(keys.StoreAgents(), agent) {
		return Checker{}, false
	}
	return Checker{Agent: agent, Keys: keys, Source: FolderFrom(env), Mode: modeOf(dev)}, true
}

func modeOf(dev bool) Mode {
	if dev {
		return ModeDev
	}
	return ModeGuard
}

// Of is Momo's licence check as a guard runs it.
func Of(env func(string) string, dev bool) Checker {
	if checker, ok := For(Momo, env, dev); ok {
		return checker
	}
	return Checker{Agent: Momo, Mode: modeOf(dev)}
}
