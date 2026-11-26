package observe

import (
	"context"
	"maps"
	"slices"
	"sort"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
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
	Policy       func(ctx context.Context) (contract.TrustPolicy, bool) // the policy in force
	Removals     func(ctx context.Context) *egret.ObservedRemovals      // the team-of-two removals waiting
	Tries        func(ctx context.Context) []egret.ObservedFixIt        // the failed-try counts
	Marks        roadseams.DiffSource                                   // the AI mark of an environment
	Environments func(ctx context.Context) []string                     // the environments whose AI mark is listed
	CountsPath   string                                                 // the counts file the guard writes
	Stages       func(ctx context.Context) []egret.ObservedProgress     // where each release stands
	Statements   roadseams.StatementLog                                 // the Egret statements recorded
	Refused      func(ctx context.Context) *egret.ObservedC9Refused     // what the trimmed C9 refused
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

// AIMarks is how many releases the AI made since the last person-signed one, for each listed environment where it
// made any.
func (r Road) AIMarks(ctx context.Context) []egret.ObservedAIMark {
	if r.Marks == nil || r.Environments == nil {
		return nil
	}
	var marks []egret.ObservedAIMark
	for _, environment := range slices.Sorted(slices.Values(r.Environments(ctx))) {
		mark, err := r.Marks.Mark(ctx, environment)
		if err != nil || mark.ReleasesByAI == 0 {
			continue
		}
		marks = append(marks, egret.ObservedAIMark{Environment: environment, ReleasesByAI: mark.ReleasesByAI})
	}
	return marks[:min(len(marks), maxRows)]
}

// TestEnvs reads the guard's counts file: what was held today, the runs and the ceiling of each test environment, its
// state, and how many first messages each opaque connection has held. A file that is missing or does not read leaves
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
				continue // a connection a person checked holds nothing and carries no code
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
