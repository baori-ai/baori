package phasehwire

import (
	"context"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
	"github.com/baori-ai/baori/runtime/internal/learning/health"
	momoswitch "github.com/baori-ai/baori/runtime/internal/learning/switch"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

func (w *Wired) tenantOf(*http.Request) string {
	if w.in.Tenant == "" {
		return "default"
	}
	return w.in.Tenant
}

func (w *Wired) agentsOf(context.Context, string) ([]string, error) {
	return w.agentNames(), nil
}

// agentNames is the agents the guard serves now, none before its plans are loaded.
func (w *Wired) agentNames() []string {
	if w.in.Agents == nil {
		return nil
	}
	return w.in.Agents()
}

// kept is apply's ticket sender: the one ticket of a lesson is kept in learning_tickets and sent through the outbox,
// to the ticket connection or, with none, to the console as its brief.
type kept struct{ w *Wired }

func (k kept) tenant(ctx context.Context) string {
	if caller, called := builtin.CallerOf(ctx); called && caller.Tenant != "" {
		return caller.Tenant
	}
	return k.w.tenantOf(nil)
}

func (k kept) Find(ctx context.Context, lesson string) (learning.Ticket, bool, error) {
	held, has, err := k.w.momo.tickets.Get(ctx, k.tenant(ctx), lesson)
	return held, has && held.State != learning.TicketPending, err
}

func (k kept) Create(ctx context.Context, b learning.Brief) (learning.Ticket, error) {
	sent, err := k.w.momo.outbox.Send(ctx, k.tenant(ctx), b.Lesson)
	return sent.Ticket, err
}

// limits gives apply's guard the live limits of an agent; with none every agent holds no grant.
type limits func(ctx context.Context, tenant, agent string) (apply.Limits, error)

func (l limits) Limits(ctx context.Context, tenant, agent string) (apply.Limits, error) {
	if l == nil {
		return apply.Limits{}, nil
	}
	return l(ctx, tenant, agent)
}

// ledger gives the health report the lessons that moved in a week.
type ledger struct{ l learntable.Ledger }

func (l ledger) Settled(ctx context.Context, tenant string, from, to time.Time) ([]health.Settled, error) {
	found, err := l.l.Settled(ctx, tenant, from, to)
	settled := make([]health.Settled, 0, len(found))
	for _, s := range found {
		settled = append(settled, health.Settled{Agent: s.Agent, State: s.State, Expects: s.Expects})
	}
	return settled, err
}

// fleetTop gives the health report the fleet review's top proposals over the report's weeks.
type fleetTop struct {
	r   fleet.Reviewer
	now func() time.Time
}

func (f fleetTop) Top(ctx context.Context, tenant string, n int) ([]health.Fleet, error) {
	review, err := f.r.Run(ctx, tenant, health.WeekOf(f.now().AddDate(0, 0, -7*learning.DefaultWeeks)))
	top := []health.Fleet{}
	for _, p := range review.Top {
		if len(top) == n {
			break
		}
		top = append(top, health.Fleet{Kind: p.Kind, Agents: p.Agents, Gain: p.Gain})
	}
	return top, err
}

// roster is the agents the Momo switch lists, each with its own switch.
type roster struct{ w *Wired }

func (r roster) Agents(ctx context.Context, tenant string) ([]momoswitch.Found, error) {
	names, _ := r.w.agentsOf(ctx, tenant)
	found := make([]momoswitch.Found, 0, len(names))
	for _, name := range names {
		sw, err := r.w.momo.switches.Get(ctx, tenant, name)
		if err != nil {
			return nil, err
		}
		found = append(found, momoswitch.Found{Agent: name, On: sw.On})
	}
	return found, nil
}

// Serving names the agents the guard serves once its plans are loaded, as the roster, the learned list and the fleet
// review list them.
func (w *Wired) Serving(agents func() []string) {
	w.in.Agents = agents
}
