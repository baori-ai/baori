package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// runListSize bounds GET /api/runs. A run outside it with a pending approval or a parked write still reaches the rail
// through GET /api/approvals and GET /api/parked.
const runListSize = 100

// RunRow is one line of the run list. The guard totals duration and spend, so the view never does.
type RunRow struct {
	ID               string    `json:"id"`
	Agent            string    `json:"agent"`
	State            string    `json:"state"`
	Created          time.Time `json:"created"`
	DurationMs       int64     `json:"durationMs"`
	Spend            *float64  `json:"spend"`
	Currency         string    `json:"currency,omitempty"`
	PendingApprovals int       `json:"pendingApprovals"`
	// Actor is who started the run; Reason says why a skipped scheduled time started nothing.
	Actor  events.Actor `json:"actor"`
	Reason string       `json:"reason,omitempty"`
}

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	runs, err := s.options.Store.Runs("")
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	pending, err := s.pendingByRun()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	rows := make([]RunRow, 0, min(len(runs), runListSize))
	for _, run := range newestRuns(slices.DeleteFunc(runs, func(run store.Run) bool {
		return !s.mayAgent(callerOf(r), run.Agent)
	})) {
		stream, err := s.options.Store.Events(run.ID, 0)
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		row := summarize(run, stream)
		row.PendingApprovals = pending[run.ID]
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": rows})
}

func (s *Server) pendingByRun() (map[string]int, error) {
	approvals, err := s.options.Store.PendingApprovals()
	if err != nil {
		return nil, fmt.Errorf("listing the pending approvals: %w", err)
	}
	pending := map[string]int{}
	for _, approval := range approvals {
		pending[approval.RunID]++
	}
	return pending, nil
}

// newestRuns takes the store's order, oldest first and stable, and gives the newest runs newest first. Equal start
// times keep that order reversed, so two reads agree.
func newestRuns(runs []store.Run) []store.Run {
	ordered := slices.Clone(runs)
	slices.Reverse(ordered)
	slices.SortStableFunc(ordered, func(a, b store.Run) int { return b.Created.Compare(a.Created) })
	return ordered[:min(len(ordered), runListSize)]
}

// summarize reads a run's duration and spend from its own events.
func summarize(run store.Run, stream []events.Event) RunRow {
	row := RunRow{
		ID: run.ID, Agent: run.Agent, State: run.Status, Created: run.Created, Actor: run.Actor, Reason: run.Reason,
	}
	if len(stream) > 0 {
		row.DurationMs = stream[len(stream)-1].Timestamp.Sub(stream[0].Timestamp.Time).Milliseconds()
	}
	for _, event := range stream {
		spendOf(event, &row)
	}
	return row
}

func spendOf(event events.Event, row *RunRow) {
	if event.Type == events.TypeCustom && event.Name == events.NameCostUpdated {
		setSpend(row, costOf(event.Value["runTotal"]))
		return
	}
	if event.Type == events.TypeRunFinished {
		setSpend(row, event.Cost)
	}
}

// costOf reads a total the event holds as the engine's own value or as decoded JSON.
func costOf(value any) *events.Cost {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var cost events.Cost
	if json.Unmarshal(data, &cost) != nil {
		return nil
	}
	return &cost
}

func setSpend(row *RunRow, cost *events.Cost) {
	if cost == nil || cost.Money == nil {
		return
	}
	row.Spend = &cost.Money.Amount
	row.Currency = cost.Money.Currency
}
