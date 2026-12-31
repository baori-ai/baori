package unheard_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/unheard"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	askPath = "ask"
	runID   = "run-1"
)

var errDown = errors.New("the store is down")

// shelf is a store with one page of answers after another, and one run.
type shelf struct {
	pages             [][]store.Approval
	pending           []store.Approval
	run               store.Run
	steps             []store.StepResult
	noList, noPending error
	noRun             map[string]error
	noWrite           error
	told              []string
	listed            int
}

func (s *shelf) AnsweredApprovals(_ time.Time, after int64, _ int) ([]store.Approval, int64, error) {
	s.listed++
	if s.noList != nil || int(after) >= len(s.pages) {
		return nil, after, s.noList
	}
	return s.pages[after], after + 1, nil
}

func (s *shelf) PendingApprovals() ([]store.Approval, error) { return s.pending, s.noPending }

func (s *shelf) LoadRun(id string) (store.Run, []store.StepResult, error) {
	return s.run, s.steps, s.noRun[id]
}

func answered(run, status string) store.Approval {
	return store.Approval{RunID: run, Path: askPath, Status: status}
}

// waiting is a run at an approval that has its answer in the store alone.
func waiting(status string) *shelf {
	return &shelf{
		pages: [][]store.Approval{{answered(runID, status)}},
		run:   store.Run{ID: runID, Status: store.RunWaiting},
		steps: []store.StepResult{{Path: "before"}, {Path: askPath, Status: events.StatusWaiting}},
	}
}

// passOver does one pass and gives what it did.
func passOver(s *shelf, keeps, busy bool) ([]string, error) {
	did := []string{}
	note := func(what string) func(store.Approval) error {
		return func(a store.Approval) error { did = append(did, what+" "+a.RunID); return s.noWrite }
	}
	err := unheard.Sweep{
		Store: s, Now: time.Now, Keeps: func() bool { return keeps }, Busy: func(string) bool { return busy },
		Resume: func(id string) { did = append(did, "resume "+id) }, Expire: note("expire"), Record: note("record"),
		Failed: func(id string, err error) { s.told = append(s.told, id+": "+err.Error()) },
	}.Pass()
	return did, err
}

// @obligation AC-105
func TestAC105APassDoesForEachAnswerOnlyWhatItsStepStillNeeds(t *testing.T) {
	for name, one := range map[string]struct {
		change      func(s *shelf)
		status      string
		keeps, busy bool
		want        []string
	}{
		"an answer the step never got":     {status: store.ApprovalApproved, want: []string{"record run-1"}},
		"a deadline the step never got":    {status: store.ApprovalExpired, want: []string{"expire run-1"}},
		"a control that keeps the answers": {status: store.ApprovalApproved, keeps: true},
		"a run in hand":                    {status: store.ApprovalApproved, busy: true},
		"a step that has its answer": {
			status: store.ApprovalApproved, want: []string{"resume run-1"},
			change: func(s *shelf) { s.steps[1].Answered = &store.Approval{Status: store.ApprovalApproved} },
		},
		"a run that went on": {status: store.ApprovalApproved, change: func(s *shelf) { s.run.Status = store.RunCompleted }},
		"a step not reached": {status: store.ApprovalApproved, change: func(s *shelf) { s.steps = nil }},
		"a step asked again": {status: store.ApprovalApproved, change: func(s *shelf) {
			s.pending = []store.Approval{answered("run-2", store.ApprovalPending), answered(runID, store.ApprovalPending)}
		}},
	} {
		s := waiting(one.status)
		if one.change != nil {
			one.change(s)
		}
		if did, err := passOver(s, one.keeps, one.busy); err != nil || !slices.Equal(did, one.want) {
			t.Errorf("AC-105 %s: the pass did %v (%v), want %v", name, did, err, one.want)
		}
	}
}

// @obligation AC-105
func TestAC105OneRunThatCannotBeReadIsToldAndThePassGoesOnToTheNextPage(t *testing.T) {
	s := waiting(store.ApprovalApproved)
	lost := slices.Repeat([]store.Approval{answered("lost", store.ApprovalApproved)}, slowtool.Batch)
	s.pages, s.noRun = [][]store.Approval{lost, s.pages[0]}, map[string]error{"lost": errDown}
	did, err := passOver(s, false, false)
	if err != nil || len(s.told) != slowtool.Batch || !strings.HasPrefix(s.told[0], "lost: loading run lost") {
		t.Errorf("AC-105 the lost run gave %v and told %v", err, s.told)
	}
	if !slices.Equal(did, []string{"record run-1"}) || s.listed != 2 {
		t.Errorf("AC-105 the pass did %v over %d pages", did, s.listed)
	}
}

// @obligation AC-105
func TestAC105ARunWhoseAnswerCannotBeWrittenIsToldAndIsNoErrorOfThePass(t *testing.T) {
	for _, status := range []string{store.ApprovalApproved, store.ApprovalExpired} {
		s := waiting(status)
		s.noWrite = errDown
		if did, err := passOver(s, false, false); err != nil || len(did) != 1 ||
			!slices.Equal(s.told, []string{runID + ": " + errDown.Error()}) {
			t.Errorf("AC-105 a %s answer gave %v (%v) and told %v", status, did, err, s.told)
		}
	}
}

// @obligation AC-105
func TestAC105AListThatCannotBeReadChangesNoRun(t *testing.T) {
	for _, change := range []func(*shelf){
		func(s *shelf) { s.noList = errDown }, func(s *shelf) { s.noPending = errDown },
	} {
		s := waiting(store.ApprovalApproved)
		change(s)
		if did, err := passOver(s, false, false); !errors.Is(err, errDown) || len(did) != 0 {
			t.Errorf("AC-105 the pass did %v (%v)", did, err)
		}
	}
}
