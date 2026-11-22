// Package health makes the weekly health report Momo stores on Monday 09:00: per agent the three numbers (does it
// work, what does it cost, is it safe), the lessons accepted, refused, not answered and applied and the measure the
// applied ones moved, the fleet review top 5 and the anomalies, naming the scans that were partial. It is arithmetic
// over the weekly rows and the settled lessons, and it names no person: nothing it reads holds one.
package health

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Moved is a measure an applied lesson moved: the agent's number the week before and the week of the report.
type Moved struct {
	Measure learning.Measure `json:"measure"`
	Before  float64          `json:"before"`
	After   float64          `json:"after"`
}

// Line is one agent's week.
type Line struct {
	Agent       string  `json:"agent"`
	Works       float64 `json:"works"`
	Costs       float64 `json:"costs"`
	Safe        float64 `json:"safe"`
	Accepted    int     `json:"accepted"`
	Refused     int     `json:"refused"`
	NotAnswered int     `json:"notAnswered"`
	Applied     int     `json:"applied"`
	Moved       []Moved `json:"moved"`
}

// Fleet is one fleet review proposal, with its expected gain.
type Fleet struct {
	Kind   learning.Kind `json:"kind"`
	Agents []string      `json:"agents"`
	Gain   float64       `json:"gain"`
}

// Anomaly is a number past the anomaly factor times its median.
type Anomaly struct {
	Agent   string  `json:"agent"`
	Measure string  `json:"measure"`
	Value   float64 `json:"value"`
	Median  float64 `json:"median"`
}

// Report is the weekly health report, the shape of the healthReport schema.
type Report struct {
	Week      string    `json:"week"`
	Partial   bool      `json:"partial"`
	Agents    []Line    `json:"agents"`
	Fleet     []Fleet   `json:"fleet"`
	Anomalies []Anomaly `json:"anomalies"`
}

// Weekly is a report with the agents whose scan was partial named and the report as plain text for a person.
type Weekly struct {
	Report        Report   `json:"report"`
	PartialAgents []string `json:"partialAgents"`
	Text          string   `json:"text"`
}

// Settled is a lesson that moved in the week.
type Settled struct {
	Agent   string
	State   learning.State
	Expects learning.Measure
}

// Ledger gives the lessons of a tenant that moved from one time up to another.
type Ledger interface {
	Settled(ctx context.Context, tenant string, from, to time.Time) ([]Settled, error)
}

// FleetReview gives the fleet review's best proposals, best first.
type FleetReview interface {
	Top(ctx context.Context, tenant string, n int) ([]Fleet, error)
}

// Maker makes the report from the weekly rows, the settled lessons and the fleet review.
type Maker struct {
	Lessons learning.LessonStore
	Ledger  Ledger
	Fleet   FleetReview
	// Agents are the agents the report covers.
	Agents func(ctx context.Context, tenant string) ([]string, error)
	// Weeks is how many weekly rows an anomaly is measured against; Factor is how many times its median counts.
	Weeks  int
	Factor float64
	Top    int
}

// WeekOf is the ISO week, written YYYY-Www, a time falls in.
func WeekOf(at time.Time) string {
	year, week := at.UTC().ISOWeek()
	return fmt.Sprintf("%d-W%02d", year, week)
}

// Make makes the report of the week that ended before now, which on Monday 09:00 is the week just finished.
func (m Maker) Make(ctx context.Context, tenant string, now time.Time) (Weekly, error) {
	end := weekStart(now)
	start := end.AddDate(0, 0, -7)
	agents, err := m.Agents(ctx, tenant)
	if err != nil {
		return Weekly{}, fmt.Errorf("listing the agents of the report: %w", err)
	}
	settled, err := m.Ledger.Settled(ctx, tenant, start, end)
	if err != nil {
		return Weekly{}, fmt.Errorf("reading the lessons of the week: %w", err)
	}
	sort.Strings(agents)
	weekly := Weekly{Report: Report{Week: WeekOf(start), Agents: []Line{}, Fleet: []Fleet{}, Anomalies: []Anomaly{}}}
	for _, agent := range agents {
		if err := m.agent(ctx, tenant, agent, settled, &weekly); err != nil {
			return Weekly{}, err
		}
	}
	top, err := m.Fleet.Top(ctx, tenant, m.top())
	if err != nil {
		return Weekly{}, fmt.Errorf("reading the fleet review: %w", err)
	}
	weekly.Report.Fleet = rankFleet(top, m.top())
	weekly.Report.Partial = len(weekly.PartialAgents) > 0
	weekly.Text = Text(weekly)
	return weekly, nil
}

func (m Maker) top() int {
	if m.Top <= 0 {
		return learning.DefaultFleetTop
	}
	return min(m.Top, learning.DefaultFleetTop)
}

func weekStart(at time.Time) time.Time {
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func rankFleet(items []Fleet, n int) []Fleet {
	ranked := append([]Fleet{}, items...)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Gain > ranked[j].Gain })
	return ranked[:min(len(ranked), n)]
}
