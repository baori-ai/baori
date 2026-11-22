package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
)

type issueOut struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	Count int      `json:"count"`
	Runs  []string `json:"runs"`
}

type rowOut struct {
	Week        string         `json:"week"`
	Runs        int            `json:"runs"`
	Succeeded   int            `json:"succeeded"`
	GuardPassed int            `json:"guardPassed"`
	CostMicros  int64          `json:"costMicros"`
	Signals     map[string]int `json:"signals"`
	Partial     bool           `json:"partial"`
}

func rowOf(n learning.Numbers) rowOut {
	kinds := map[string]int{}
	for kind, count := range n.Signals {
		kinds[string(kind)] = count
	}
	return rowOut{
		Week: n.Week, Runs: n.Runs, Succeeded: n.Succeeded, GuardPassed: n.GuardPassed,
		CostMicros: n.CostMicros, Signals: kinds, Partial: n.Partial,
	}
}

func (d Deps) signals(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in struct {
		Agent string `json:"agent"`
	}
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	settings := d.Settings(ctx, c.Tenant)
	scan := signals.Options{
		Tenant: c.Tenant, Agent: in.Agent, AnomalyFactor: settings.AnomalyFactor,
		Weeks: settings.Weeks, Only: settings.Surprising[in.Agent].Signals,
		Budget: signals.Budget{Share: settings.BudgetShare, Capacity: d.Capacity(ctx, c.Tenant, in.Agent)},
	}
	if factor := settings.Surprising[in.Agent].AnomalyFactor; factor > 0 {
		scan.AnomalyFactor = factor
	}
	result, err := d.Scanner.Scan(ctx, scan)
	if err != nil {
		return nil, err
	}
	issues := make([]issueOut, 0, len(result.Issues))
	for _, issue := range result.Issues {
		issues = append(issues, issueOut{Name: issue.Name, Kind: string(issue.Kind), Count: issue.Count, Runs: issue.Runs})
	}
	return struct {
		rowOut
		Issues  []issueOut           `json:"issues"`
		Stable  []signals.Stable     `json:"stable"`
		Roles   []learning.RoleCount `json:"roles"`
		Pages   int                  `json:"pages"`
		Partial bool                 `json:"partial"`
	}{rowOf(result.Numbers), issues, nonNil(result.Stable), result.Roles, result.Pages, result.Partial}, nil
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func (d Deps) cases(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in struct {
		Agent string `json:"agent"`
		Limit int    `json:"limit"`
	}
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	kept, err := d.Cases.Cases(ctx, c.Tenant, in.Agent, learning.SortKept, in.Limit)
	if err != nil {
		return nil, fmt.Errorf("reading the kept cases of %s: %w", in.Agent, err)
	}
	return map[string]any{"cases": nonNil(kept)}, nil
}

func (d Deps) numbers(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in struct {
		Agent string `json:"agent"`
		Weeks int    `json:"weeks"`
	}
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	rows, err := d.Lessons.Numbers(ctx, c.Tenant, in.Agent, max(in.Weeks, 1))
	if err != nil {
		return nil, fmt.Errorf("reading the weekly rows of %s: %w", in.Agent, err)
	}
	out := make([]rowOut, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowOf(row))
	}
	return map[string]any{"rows": out}, nil
}

type matchOut struct {
	Pattern string   `json:"pattern"`
	Found   []string `json:"found"`
	Matched []string `json:"matched"`
}

func (d Deps) fleetMap(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	if err := decode(input, &struct{}{}); err != nil {
		return nil, err
	}
	profiles, err := d.Profiles.Profiles(ctx, c.Tenant)
	if err != nil {
		return nil, fmt.Errorf("reading the agents' plans: %w", err)
	}
	open, err := d.Open.OpenLessons(ctx, c.Tenant)
	if err != nil {
		return nil, fmt.Errorf("reading the open lessons: %w", err)
	}
	byAgent := map[string]fleet.Profile{}
	for _, p := range profiles {
		byAgent[p.Agent] = p
	}
	found := make([]fleet.Found, 0, len(open))
	for _, l := range open {
		found = append(found, fleet.Found{Lesson: l, Profile: byAgent[l.Agent]})
	}
	matches := []matchOut{}
	for _, p := range fleet.Consolidate(found) {
		names := []string{}
		for _, l := range fleet.Matched(p, profiles) {
			names = append(names, l.Agent)
		}
		matches = append(matches, matchOut{Pattern: p.Key, Found: p.Agents, Matched: names})
	}
	settings := d.Settings(ctx, c.Tenant)
	from := signals.Week(d.Clock().Add(-time.Duration(max(settings.Weeks, 1)) * 7 * 24 * time.Hour))
	reviewed, err := d.Reviewer.Run(ctx, c.Tenant, from)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"agents": profiles, "matches": matches, "review": nonNil(reviewed.Top),
		"partial": reviewed.Partial,
	}, nil
}
