package controls_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func asOperator(*http.Request) controls.Caller { return controls.Caller{Who: dev, Operator: true} }

type controlsOnly struct{ store.Controls }

type unlisted struct {
	*memory.Store
	status string
}

func (u unlisted) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	if status == u.status {
		return nil, 0, errBroken
	}
	return u.Store.LapsedRuns(status, now, after, limit)
}

// AC-30: the operator reads the held runs and counts the runs queued for later past one page.
func TestAC30TheOperatorReadsTheHeldRunsAndCountsEveryQueuedRun(t *testing.T) {
	s := memory.New()
	_ = s.CreateRun(store.Run{ID: "run_held", Agent: "shop", Status: store.RunHeld})
	for i := range 101 {
		_ = s.CreateRun(store.Run{ID: "run_q" + string(rune('A'+i)), Status: store.RunQueued})
	}
	made, _ := service(t, s)
	code, read := call(t, made.Handler(asOperator), http.MethodGet, controls.Path, "")
	held, _ := read["heldRuns"].([]any)
	if code != http.StatusOK || len(held) != 1 || read["queued"] != float64(101) {
		t.Errorf("the operator read %d, held %v, queued %v", code, held, read["queued"])
	}
	bare, _ := service(t, controlsOnly{memory.New()})
	if code, read := call(t, bare.Handler(asOperator), http.MethodGet, controls.Path, ""); code != http.StatusOK ||
		read["heldRuns"] != nil {
		t.Errorf("a store that lists no runs gave %d %v", code, read)
	}
	for _, status := range []string{store.RunHeld, store.RunQueued} {
		broken, _ := service(t, unlisted{memory.New(), status})
		if code, _ := call(t, broken.Handler(asOperator), http.MethodGet, controls.Path, ""); code !=
			http.StatusServiceUnavailable {
			t.Errorf("a store that cannot list the %s runs gave %d", status, code)
		}
	}
}

// AC-19: a control the cross-origin protection refused is recorded; any other request records nothing.
func TestAC19ARefusedCrossSiteControlIsRecorded(t *testing.T) {
	s := memory.New()
	made, _ := service(t, s)
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, controls.Path + "/stop"},
		{http.MethodGet, controls.Path + "/stop"},
		{http.MethodPost, controls.Path + "/lift"},
		{http.MethodPost, "/api/runs"},
	} {
		made.RefuseCrossSite(httptest.NewRequestWithContext(t.Context(), c.method, c.path, nil), "cross-origin")
	}
	records, _ := s.ControlRecords(10)
	if len(records) != 1 || records[0].Who != controls.CrossSite || records[0].Outcome != store.ControlRefused {
		t.Errorf("the records are %+v, want one refused stop from another site", records)
	}
}

// FR-12: a column the table does not hold is told as an error, and a column the control lets through has no sentence.
func TestFR12AnUnknownColumnIsToldAndAColumnLetThroughHasNoSentence(t *testing.T) {
	s := memory.New()
	made, _ := service(t, s)
	if err := apply(t, made, store.ControlPause); err != nil {
		t.Fatal(err)
	}
	if _, err := made.Verdict("weather"); err == nil {
		t.Error("an unknown column gave a verdict")
	}
	verdict, err := made.Verdict(seams.ColumnRunningWork)
	if err != nil || verdict.Sentence != "" {
		t.Errorf("running work under Pause gave %+v (%v)", verdict, err)
	}
}
