package runlog

import (
	"encoding/json"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// contractVersion is the contract_version every run-log answer carries.
const contractVersion = "1"

// Query is one read of an environment's run log: at most Limit runs, newest first, only RunID when it is set, and only
// runs older than the Since cursor when it is set.
type Query struct {
	Environment string
	RunID       string
	Since       string
	Limit       int
}

// Read answers the run-log contract for a query. A run older than MaxAge is never given, even before the sweep deletes
// it; a run file that does not read is skipped. Outside the test environment every answer is dropped again, so a
// production read gives metadata only whatever the folder holds, and every answer that is given is marked outside text.
func (s *Store) Read(q Query) (contract.RunLog, error) {
	out := contract.RunLog{ContractVersion: contractVersion, Environment: q.Environment, Runs: []contract.RunLogRunDef{}}
	stems, err := s.list(q.Environment)
	if err != nil {
		return out, err
	}
	folder, _ := s.folder(q.Environment)
	limit, last := min(max(q.Limit, 1), 50), ""
	for _, stem := range stems {
		runID, wanted := s.wanted(q, stem)
		if !wanted {
			continue
		}
		if len(out.Runs) == limit {
			cursor := contract.RunLogCursorDef(last)
			out.NextCursor = &cursor
			break
		}
		run, err := readRun(filepath.Join(folder, stem+fileExt))
		if err != nil || string(run.RunID) != runID || run.Environment != q.Environment {
			continue
		}
		out.Runs, last = append(out.Runs, marked(run)), stem
	}
	return out, nil
}

// wanted reports whether a run file is one the query reads: its run when one is named, older than the cursor when one
// is sent, and not past MaxAge. It also gives the file's run id.
func (s *Store) wanted(q Query, stem string) (string, bool) {
	started, runID, _, _ := parseStem(stem + fileExt)
	switch {
	case q.RunID != "" && runID != q.RunID, q.Since != "" && stem >= q.Since, s.aged(started):
		return runID, false
	}
	return runID, true
}

// marked gives a run with its answers marked outside text, and with none outside the test environment.
func marked(run contract.RunLogRunDef) contract.RunLogRunDef {
	for i := range run.Steps {
		if run.Environment != TestEnvironment || run.Steps[i].Answer == nil {
			run.Steps[i].Answer = nil
			continue
		}
		run.Steps[i].Answer.OutsideText = json.RawMessage("true")
		run.Steps[i].Answer.Text = trim(run.Steps[i].Answer.Text, MaxAnswer)
	}
	return run
}
