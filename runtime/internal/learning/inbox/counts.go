package inbox

import (
	"context"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Tally counts what Momo holds for a tenant: lessons by state, and the learned entries live now.
type Tally interface {
	Lessons(ctx context.Context, tenant string) (map[learning.State]int, error)
	Live(ctx context.Context, tenant string) (int, error)
}

// AgentSwitch is one agent's switch, on or off, by the agent's id.
type AgentSwitch struct {
	Agent string `json:"agent"`
	On    bool   `json:"on"`
}

// LessonCounts is how many lessons wait, were approved, refused or not answered.
type LessonCounts struct {
	Waiting     int `json:"waiting"`
	Approved    int `json:"approved"`
	Refused     int `json:"refused"`
	NotAnswered int `json:"notAnswered"`
}

// Counts is all GET /api/learning/counts gives, readable by Egret: switches, counts and the time, never content.
type Counts struct {
	Agents  []AgentSwitch `json:"agents"`
	Lessons LessonCounts  `json:"lessons"`
	Live    int           `json:"live"`
	At      time.Time     `json:"at"`
}

// lessonCountsOf folds lesson states into the four counts: open ones wait, approved ones count as approved whatever
// came after, and a failed one counts in none of the four.
func lessonCountsOf(states map[learning.State]int) LessonCounts {
	var c LessonCounts
	for state, n := range states {
		switch state {
		case learning.StateProposed, learning.StateWaiting:
			c.Waiting += n
		case learning.StateApproved, learning.StateApplied, learning.StateShipped, learning.StateProven:
			c.Approved += n
		case learning.StateRefused:
			c.Refused += n
		case learning.StateNotAnswered:
			c.NotAnswered += n
		case learning.StateFailed:
		}
	}
	return c
}

// CountsOf reads the counts of a tenant.
func (d Deps) CountsOf(ctx context.Context, tenant string) (Counts, error) {
	states, err := d.Tally.Lessons(ctx, tenant)
	if err != nil {
		return Counts{}, err
	}
	live, err := d.Tally.Live(ctx, tenant)
	if err != nil {
		return Counts{}, err
	}
	agents := []AgentSwitch{}
	for _, agent := range d.Agents() {
		s, err := d.Switches.Get(ctx, tenant, agent)
		if err != nil {
			return Counts{}, err
		}
		agents = append(agents, AgentSwitch{Agent: agent, On: s.On})
	}
	return Counts{Agents: agents, Lessons: lessonCountsOf(states), Live: live, At: d.Clock().UTC()}, nil
}

// counts serves the counts.
func (d Deps) counts(w http.ResponseWriter, r *http.Request) {
	c, err := d.CountsOf(r.Context(), d.tenant(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}
