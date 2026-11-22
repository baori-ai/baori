package signalstest

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func actorOf(name string) events.Actor {
	return events.Actor{Kind: "person", Name: name}
}

// Synthetic is a learning.RunSource that makes PerAgent runs for every agent on demand, newest first: one run in ten
// failed and the rest completed, each costing Cost.
type Synthetic struct {
	PerAgent int
	Newest   time.Time
	Cost     float64
	pages    atomic.Int64
	loads    atomic.Int64
}

var _ learning.RunSource = (*Synthetic)(nil)

// Pages is how many pages were read.
func (s *Synthetic) Pages() int { return int(s.pages.Load()) }

// Loads is how many runs were loaded.
func (s *Synthetic) Loads() int { return int(s.loads.Load()) }

func idOf(agent string, n int) string { return agent + "-" + strconv.Itoa(n) }

func (s *Synthetic) row(agent string, n int) store.RunRow {
	created := s.Newest.Add(-time.Duration(s.PerAgent-n) * time.Second)
	status := store.RunCompleted
	if n%10 == 0 {
		status = store.RunFailed
	}
	return store.RunRow{
		ID: idOf(agent, n), Agent: agent, Status: status, Created: created,
		Finished: created.Add(time.Second), Cost: store.RunCost{Amount: s.Cost, Called: true},
	}
}

// Finished gives the page of an agent's runs from the cursor, newest first.
func (s *Synthetic) Finished(_ context.Context, agent string, since time.Time, cursor string) (store.RunPage, error) {
	s.pages.Add(1)
	next := s.PerAgent - 1
	if cursor != "" {
		next, _ = strconv.Atoi(cursor)
	}
	page := store.RunPage{Runs: []store.RunRow{}}
	for ; next >= 0 && len(page.Runs) < learning.RunPage; next-- {
		row := s.row(agent, next)
		if row.Created.Before(since) {
			return page, nil
		}
		page.Runs = append(page.Runs, row)
	}
	if next >= 0 {
		page.Next = strconv.Itoa(next)
	}
	return page, nil
}

// Load gives a run of the id Finished gave.
func (s *Synthetic) Load(_ context.Context, id string) (store.Run, []store.StepResult, error) {
	s.loads.Add(1)
	var agent string
	var n int
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '-' {
			agent = id[:i]
			n, _ = strconv.Atoi(id[i+1:])
			break
		}
	}
	if agent == "" {
		return store.Run{}, nil, fmt.Errorf("no run %s", id)
	}
	row := s.row(agent, n)
	return store.Run{ID: id, Agent: agent, Tenant: "acme", Status: row.Status, Created: row.Created}, nil, nil
}

// Codes gives no codes.
func (s *Synthetic) Codes(context.Context, []string) ([]store.CodeCount, error) {
	return nil, nil
}
