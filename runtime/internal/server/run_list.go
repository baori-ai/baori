package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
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
	// ErrorCode is the catalog code the run failed with; Cost is its model cost, summed from its usage events.
	ErrorCode string        `json:"errorCode,omitempty"`
	Cost      store.RunCost `json:"cost"`
}

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		s.searchRuns(w, r)
		return
	}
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

// summarize reads a run's duration and spend from its own events. Its start is given in UTC, as a search gives it.
func summarize(run store.Run, stream []events.Event) RunRow {
	row := RunRow{
		ID: run.ID, Agent: run.Agent, State: run.Status, Created: run.Created.UTC(), Actor: run.Actor,
		Reason: run.Reason,
	}
	if len(stream) > 0 {
		row.DurationMs = stream[len(stream)-1].Timestamp.Sub(stream[0].Timestamp.Time).Milliseconds()
	}
	for _, event := range stream {
		spendOf(event, &row)
	}
	searched := store.Summarise(run, stream)
	row.ErrorCode, row.Cost = searched.ErrorCode, searched.Cost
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

var (
	agentShape = regexp.MustCompile(`^(knowledge:)?[a-z][a-z0-9-]*$`)
	codeShape  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

// runQueryOf reads a search from the page address: each filter checked, the time bounds RFC 3339.
func runQueryOf(r *http.Request) (store.RunQuery, error) {
	read := r.URL.Query()
	q := store.RunQuery{
		Agent: read.Get("agent"), Status: read.Get("status"), Code: read.Get("code"), Cursor: read.Get("cursor"),
	}
	bad := q.Agent != "" && !agentShape.MatchString(q.Agent) || q.Code != "" && !codeShape.MatchString(q.Code) ||
		q.Status != "" && !slices.Contains(runStatuses(), q.Status)
	for name, into := range map[string]*time.Time{"from": &q.From, "to": &q.To} {
		if text := read.Get(name); text != "" {
			at, err := time.Parse(time.RFC3339, text)
			bad, *into = bad || err != nil, at
		}
	}
	if bad {
		return q, errBadSearch
	}
	return q, nil
}

func runStatuses() []string {
	return []string{
		store.RunRunning, store.RunWaiting, store.RunParked, store.RunQueued, store.RunHeld, store.RunCompleted,
		store.RunStopped, store.RunFailed, store.RunSkipped,
	}
}

func refuseSearch(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

var errBadSearch = errors.New("a search filter is not one the run list knows: agent is a lowercase name, " +
	"or knowledge: and a set name for a knowledge sync, code is a lowercase name, status is a run status, " +
	"from and to are RFC 3339 times")

// visible is the agents a caller may see runs of, nil for a caller who sees all.
func (s *Server) visible(r *http.Request) ([]string, bool) {
	who := callerOf(r)
	if who.full() {
		return nil, true
	}
	agents := []string{}
	for _, route := range s.options.Entries.Table().Routes {
		if !slices.Contains(agents, route.Agent) && s.mayAgent(who, route.Agent) {
			agents = append(agents, route.Agent)
		}
	}
	return agents, len(agents) > 0
}

// searchRuns serves GET /api/runs with filters: one page of rows read from the store's search, newest first.
func (s *Server) searchRuns(w http.ResponseWriter, r *http.Request) {
	q, err := runQueryOf(r)
	if err != nil {
		refuseSearch(w, err)
		return
	}
	agents, seen := s.visible(r)
	if !seen {
		writeJSON(w, http.StatusOK, store.RunPage{Runs: []store.RunRow{}})
		return
	}
	q.Agents = agents
	page, err := s.options.Store.SearchRuns(q)
	if errors.Is(err, store.ErrBadCursor) {
		refuseSearch(w, err)
		return
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// runCodes serves GET /api/runs/codes: the error codes the caller's runs ended with, with their counts.
func (s *Server) runCodes(w http.ResponseWriter, r *http.Request) {
	agents, seen := s.visible(r)
	codes := []store.CodeCount{}
	if seen {
		found, err := s.options.Store.RunCodes(agents)
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		codes = found
	}
	writeJSON(w, http.StatusOK, map[string]any{"codes": codes})
}
