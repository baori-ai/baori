package board

import (
	"sort"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// The health codes the status carries, each beside the count of what it says.
const (
	CodeStuck      = "thing-stuck"
	CodeUnhandled  = "happening-unhandled"
	CodeJoinFlag   = "join-flagged"
	CodeQueued     = "happening-queued"
	CodeUnreadable = "picture-unreadable"
)

// Health is one health code and how many of what it says there are.
type Health struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
}

// Counts is the picture in numbers.
type Counts struct {
	Things    int `json:"things"`
	Stuck     int `json:"stuck"`
	Unhandled int `json:"unhandled"`
	Queued    int `json:"queued"`
	JoinFlags int `json:"joinFlags"`
}

// Status is what GET /api/brain/status answers: whether the Brain is installed, its version, health codes and counts.
// It never carries a business value, a key, a name or a happening.
type Status struct {
	Installed bool     `json:"installed"`
	Version   string   `json:"version"`
	Health    []Health `json:"health"`
	Counts    Counts   `json:"counts"`
}

func statusOf(d Deps, m brain.Measures, err error) Status {
	out := Status{Installed: d.Installed, Version: d.Version, Health: []Health{}}
	if err != nil {
		out.Health = append(out.Health, Health{Code: CodeUnreadable, Count: 1})
		return out
	}
	for _, n := range m.ByGroup {
		out.Counts.Things += n
	}
	out.Counts.Stuck, out.Counts.Unhandled = m.Stuck, m.Unhandled
	out.Counts.Queued, out.Counts.JoinFlags = m.Queued, m.JoinFlags
	for _, h := range []Health{
		{CodeStuck, m.Stuck}, {CodeUnhandled, m.Unhandled}, {CodeJoinFlag, m.JoinFlags}, {CodeQueued, m.Queued},
	} {
		if h.Count > 0 {
			out.Health = append(out.Health, h)
		}
	}
	sort.Slice(out.Health, func(i, j int) bool { return out.Health[i].Code < out.Health[j].Code })
	return out
}
