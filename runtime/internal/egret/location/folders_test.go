package location

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/folderwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/runfolder/retention"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const planOfTwentyDays = `{"runFolderDays":20}`

// oneRun is a run database with one run that ended at a time, on a plan that keeps its files 20 days.
type oneRun struct{ ended time.Time }

func (o oneRun) Runs(status string) ([]store.Run, error) {
	if status != store.RunCompleted {
		return nil, nil
	}
	return []store.Run{{ID: "run_1", Status: status, Plan: json.RawMessage(planOfTwentyDays)}}, nil
}

func (o oneRun) Events(string, int) ([]store.Event, error) {
	return []store.Event{{Timestamp: events.Stamp{Time: o.ended}}}, nil
}

// folderRig is a gate whose driver reaches the real setting of a guard's store, and that guard's daily sweep.
type folderRig struct {
	*opsRig
	parts folderwire.Parts
	files *runfolder.Inside
}

func newFolderRig(t *testing.T) *folderRig {
	t.Helper()
	opened, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	plans := t.TempDir()
	if err := os.WriteFile(filepath.Join(plans, "desk.json"), []byte(planOfTwentyDays), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &folderRig{opsRig: newOpsRig(t), parts: opened, files: runfolder.NewInside()}
	if err := r.files.Put(t.Context(), "run_1", "checked.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	r.cloud.guard = func(ctx context.Context, days int, asked drivers.Asked) (drivers.FolderDays, error) {
		event := gateevent.New(gateevent.SetFolders, asked.Kind, "somebody", asked.At)
		event.Days = days
		answer, err := folderwire.Set(ctx, r.parts, plans, event)
		if err == nil && answer.Days != days {
			err = drivers.ErrShorter
		}
		return drivers.FolderDays{Set: days, InForce: answer.DaysInForce, Already: answer.Already}, err
	}
	return r
}

// swept says whether the daily sweep removes the run's files so many days after it ended.
func (r *folderRig) swept(t *testing.T, days int) bool {
	t.Helper()
	least := folderwire.Least(func(string) string { return "baori-env-staging" }, r.parts)
	removed, err := retention.Sweep{
		Folder: r.files, Runs: oneRun{ended: now}, Least: least,
		Now: func() time.Time { return now.Add(time.Duration(days)*24*time.Hour - time.Second) },
	}.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return len(removed) > 0
}

func keepFor(days int) func(map[string]any) {
	return with("values", map[string]any{"run_folder_days": days})
}

// Egret makes run folders stay longer and never shorter. A person shortens the setting, and the signed plan's longer
// number still holds.
//
// @obligation AC-99
func TestAC99EgretNeverShortensRetentionAndTheSignedPlanStillCounts(t *testing.T) {
	r := newFolderRig(t)
	days := func(key string, asked int, want int64) {
		t.Helper()
		if got := r.send(t, key, r.ask(OpLifecycleSet, keepFor(asked))).good(t); *got.Result.RunFolderDays != want {
			t.Fatalf("AC-99 asking %d days answered %d in force, want %d", asked, *got.Result.RunFolderDays, want)
		}
	}
	days(egretKey, 30, 30)
	if r.swept(t, 30) {
		t.Fatal("AC-99 the sweep removed the files before 30 days")
	}
	r.send(t, egretKey, r.ask(OpLifecycleSet, keepFor(14))).is(t, http.StatusForbidden, chain.CodeGateCallerNotAllowed)
	r.send(t, person, r.ask(OpLifecycleSet, keepFor(13))).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	if r.swept(t, 30) {
		t.Fatal("AC-99 a refused request shortened the retention")
	}
	days(person, 14, 20)
	if r.swept(t, 20) {
		t.Fatal("AC-99 the sweep removed the files before the 20 days of the signed plan")
	}
	if !r.swept(t, 21) {
		t.Fatal("AC-99 the sweep kept the files after both numbers had passed")
	}
}
