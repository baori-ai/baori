package observe

import (
	"context"
	"maps"
	"slices"
	"sort"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// maxRows is the most rows a list of observed state holds (the contract's own limit).
const maxRows = 51

// Road is the roadseams.ObservedSources of the runtime road: each block is read from the part that owns it, and a part
// that is not bound leaves its block out. It carries numbers, environment names and opaque connection ids, never an
// email, a number to call, a person's name or the text of a message: the statement's company state, the policy's
// reach and the keys' labels are never read into a block.
type Road struct {
	// the policy in force
	Policy func(ctx context.Context) (contract.TrustPolicy, bool)
	// the team-of-two removals waiting
	Removals func(ctx context.Context) *egret.ObservedRemovals
	// the failed-try counts
	Tries func(ctx context.Context) []egret.ObservedFixIt
	// the counts file the guard writes
	CountsPath string
	// where each release stands
	Stages func(ctx context.Context) []egret.ObservedProgress
	// the Egret statements recorded
	Statements roadseams.StatementLog
	// what the trimmed C9 refused
	Refused func(ctx context.Context) *egret.ObservedC9Refused
}

var _ roadseams.ObservedSources = Road{}

// Limits is the plan limit and how many environments the policy names, nil when the policy has no limits.
func (r Road) Limits(ctx context.Context) *egret.ObservedLimits {
	if r.Policy == nil {
		return nil
	}
	current, ok := r.Policy(ctx)
	if !ok || current.Limits == nil {
		return nil
	}
	return &egret.ObservedLimits{
		MaxEnvironments: int(current.Limits.MaxEnvironments), Environments: len(current.Environments),
	}
}

// RemovalsPending is how many key removals wait to be final, nil when none.
func (r Road) RemovalsPending(ctx context.Context) *egret.ObservedRemovals {
	if r.Removals == nil {
		return nil
	}
	return r.Removals(ctx)
}

// FixIt is the failed-try count of each environment that has any.
func (r Road) FixIt(ctx context.Context) []egret.ObservedFixIt {
	if r.Tries == nil {
		return nil
	}
	return r.Tries(ctx)
}

// TestEnvs reads the guard's counts file: what was held today, the runs and the ceiling of each test environment, its
// state, and how many first messages each opaque connection has held; a connection a person checked holds nothing
// and carries no code. A file that is missing or does not read leaves
// the block out.
func (r Road) TestEnvs(_ context.Context) []egret.ObservedTestEnv {
	if r.CountsPath == "" {
		return nil
	}
	counts, err := policyfeed.ReadCounts(r.CountsPath)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(counts.Environments))
	for name := range counts.Environments {
		names = append(names, name)
	}
	sort.Strings(names)
	var envs []egret.ObservedTestEnv
	for _, name := range names[:min(len(names), maxRows)] {
		counted := counts.Environments[name]
		env := egret.ObservedTestEnv{
			Environment: name, HeldToday: counted.HeldToday, RunsToday: counted.RunsToday, Ceiling: counted.Ceiling,
			State: counted.State,
		}
		for _, connection := range slices.Sorted(maps.Keys(counted.FirstContact)) {
			if counted.FirstContact[connection] <= 0 {
				continue
			}
			env.FirstContact = append(env.FirstContact, egret.ObservedFirstContact{
				Connection: connection, Held: counted.FirstContact[connection], Code: egret.FirstContactHeld,
			})
		}
		envs = append(envs, env)
	}
	return envs
}

// Progress is where each release stands on the runtime road.
func (r Road) Progress(ctx context.Context) []egret.ObservedProgress {
	if r.Stages == nil {
		return nil
	}
	return r.Stages(ctx)
}

// Statement is the last Egret statement recorded: its sequence, its digest and when it was issued, in Unix seconds.
// The statement's company state is never read.
func (r Road) Statement(ctx context.Context) *egret.ObservedStatement {
	if r.Statements == nil {
		return nil
	}
	latest, ok, err := r.Statements.Latest(ctx)
	if err != nil || !ok {
		return nil
	}
	return &egret.ObservedStatement{
		Sequence: latest.Sequence, Digest: latest.Digest, AppliedAt: latest.IssuedAt.Unix(),
	}
}

// C9Refused is what the trimmed C9 refused.
func (r Road) C9Refused(ctx context.Context) *egret.ObservedC9Refused {
	if r.Refused == nil {
		return nil
	}
	return r.Refused(ctx)
}

// RoadRefused counts and logs a refusal the runtime road answered, so a refusal before the runner, such as an old
// sequence or a wrong media type, reaches the next observed state with its code like any other. It matches
// road.OnRefuse: the connector wiring plugs it into road.WithOnRefuse for each road handler. The environment is not
// kept, since observed state names no environment beside its own refusals. It is safe for many requests at once.
func (o *Observer) RoadRefused(code, _ string) {
	if o == nil || o.Refusals == nil {
		return
	}
	o.Refusals.Refused(apply.ClassOf(code), code)
}
