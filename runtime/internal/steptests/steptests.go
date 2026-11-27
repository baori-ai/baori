// Package steptests serves the step test results of the last test run to the living view (I9), so a draft box turns
// solid within one second of its result. It runs on a baori dev guard only, which listens on this machine only.
package steptests

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/jsonanswer"
)

// Pattern is the route the view polls.
const Pattern = "GET /api/step-tests"

// FileName is the results file the test run writes beside the compiled plans, under .baori.
const FileName = "step-tests.json"

// maxSize bounds the results file the route reads.
const maxSize = 1 << 20

// Result is the tests of one step, as the last test run reported them.
type Result struct {
	Step   string `json:"step"`
	Passed int    `json:"passed"`
	Failed int    `json:"failed"`
}

// answer is the body of the route.
type answer struct {
	Results []Result `json:"results"`
}

// FileOf is the results file of a project whose compiled plans are in plans: .baori/step-tests.json.
func FileOf(plans string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(plans)), FileName)
}

// noFeed is the answer before any test run wrote results: no results field, so the view keeps its old line states.
type noFeed struct{}

// Handler answers the saved results. No file yet answers no results field: no test has run, so nothing is drawn as
// draft and the view keeps its old line states. A saved empty list means a test run named no step: every step is draft.
func Handler(file string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		results, err := read(file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			jsonanswer.Write(w, http.StatusOK, noFeed{})
		case err != nil:
			jsonanswer.Write(w, http.StatusInternalServerError, jsonanswer.Sentence(
				"The step test results could not be read. Run baori test again to write them."))
		default:
			jsonanswer.Write(w, http.StatusOK, answer{Results: results})
		}
	})
}

func read(file string) ([]Result, error) {
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile(filepath.Base(file))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSize {
		return nil, errors.New("steptests: the results file is too large")
	}
	var saved answer
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, err
	}
	return valid(saved.Results), nil
}

// valid drops a row with no step or a negative count, so the view never draws from a broken row.
func valid(rows []Result) []Result {
	kept := []Result{}
	for _, row := range rows {
		if row.Step != "" && row.Passed >= 0 && row.Failed >= 0 {
			kept = append(kept, row)
		}
	}
	return kept
}
