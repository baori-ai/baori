package learning

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// StoreRuns is the one RunSource: finished runs read through store.Store's SearchRuns, LoadRun and RunCodes only.
type StoreRuns struct {
	Store store.Store
}

var _ RunSource = StoreRuns{}

// Finished gives one page of an agent's runs created since a time, RunPage at a time, from the cursor given.
func (s StoreRuns) Finished(_ context.Context, agent string, since time.Time, cursor string) (store.RunPage, error) {
	return s.Store.SearchRuns(store.RunQuery{Agent: agent, From: since, Cursor: cursor, Limit: RunPage})
}

// Load gives a run and its step results.
func (s StoreRuns) Load(_ context.Context, run string) (store.Run, []store.StepResult, error) {
	return s.Store.LoadRun(run)
}

// Codes gives the error codes the agents' runs ended with.
func (s StoreRuns) Codes(_ context.Context, agents []string) ([]store.CodeCount, error) {
	return s.Store.RunCodes(agents)
}
