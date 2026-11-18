package slowtool_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const runOne = "run_1"

const verifyPath = "verify"

type worker struct {
	answer wire.ExecuteResponse
	seen   wire.ExecuteRequest
}

func (w *worker) Execute(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	w.seen = req
	return w.answer, nil
}

type door struct{}

func (door) Mint(ref tickets.Ref) string { return "https://door/tickets/" + ref.RunID }

func TestAC115AStepWithNoDeadlineGetsTheOneHourDefault(t *testing.T) {
	w := &worker{answer: wire.ExecuteResponse{Parked: true}}
	ctx, call := slowtool.WithTicket(context.Background(), door{}, runOne, verifyPath, now(), 0)
	answer, err := slowtool.Execute(ctx, w, wire.ExecuteRequest{Path: verifyPath, Attempt: 2})
	if err != nil || w.seen.Ticket == nil || !w.seen.Ticket.Deadline.Equal(now().Add(time.Hour)) {
		t.Fatalf("the call carried %+v %v", w.seen.Ticket, err)
	}
	if answer.Output.(map[string]any)["parked"] != true {
		t.Errorf("the answer shows %v", answer.Output)
	}
	res := call.Park(store.StepResult{Status: events.StatusDone, Output: answer.Output})
	if res.Status != events.StatusWaiting || res.Awaiting != "ticket:verify#2" || !res.Untrusted ||
		res.Output.(map[string]any)["deadline"] != "2026-11-18T13:00:00Z" {
		t.Errorf("a parked call left %+v", res)
	}
	failed := store.StepResult{Status: events.StatusFailed}
	if call.Park(failed).Status != events.StatusFailed {
		t.Error("a failed call was parked")
	}
}

func TestAC116AQuickCallCarriesNoTicketAndAValueIsNotParked(t *testing.T) {
	w := &worker{answer: wire.ExecuteResponse{Output: 1}}
	if _, err := slowtool.Execute(context.Background(), w, wire.ExecuteRequest{}); err != nil || w.seen.Ticket != nil {
		t.Errorf("a quick call carried %+v", w.seen.Ticket)
	}
	ctx, call := slowtool.WithTicket(context.Background(), nil, runOne, verifyPath, now(), time.Minute)
	answer, _ := slowtool.Execute(ctx, w, wire.ExecuteRequest{})
	done := store.StepResult{Status: events.StatusDone, Output: answer.Output}
	if w.seen.Ticket != nil || call.Park(done).Status != events.StatusDone {
		t.Error("a call with no minter or a returned value was parked")
	}
}

type broken struct {
	*memory.Store
	lapsed, held, answers, save, load error
}

func (b broken) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	if b.lapsed != nil {
		return nil, 0, b.lapsed
	}
	return b.Store.LapsedRuns(status, now, after, limit)
}

func (b broken) UndeliveredAnswers(after store.TicketAnswer, limit int) ([]store.TicketAnswer, error) {
	if b.held != nil {
		return nil, b.held
	}
	return b.Store.UndeliveredAnswers(after, limit)
}

func (b broken) TicketAnswers(runID string) ([]store.TicketAnswer, error) {
	if b.answers != nil {
		return nil, b.answers
	}
	return b.Store.TicketAnswers(runID)
}

func (b broken) SaveTicketAnswer(answer store.TicketAnswer) (store.TicketAnswer, bool, error) {
	if b.save != nil {
		return store.TicketAnswer{}, false, b.save
	}
	return b.Store.SaveTicketAnswer(answer)
}

func (b broken) LoadRun(runID string) (store.Run, []store.StepResult, error) {
	if b.load != nil {
		return store.Run{}, nil, b.load
	}
	return b.Store.LoadRun(runID)
}

var errDown = errors.New("down")

func answering(held store.Store) slowtool.Answering {
	return slowtool.Answering{
		Store: held, Now: now,
		Deliver: func(string, string, any) error { return nil },
		Free:    func(string) bool { return true }, Drive: func(string) {},
	}
}

func TestSlowToolAnswersSayWhyTheyFail(t *testing.T) {
	held := memory.New()
	good := `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"verify","kind":"tool","tool":"v","access":"read",` +
		`"slow":true,"deadline":"1h","output":{"type":"object"}}]}`
	bad := `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"verify","kind":"tool","tool":"v","access":"read",` +
		`"slow":true,"deadline":"1h","output":{"type":"nothing"}}]}`
	for id, text := range map[string]string{"run_good": good, "run_bad": bad, "run_garbled": "{"} {
		_ = held.CreateRun(store.Run{ID: id, Status: store.RunWaiting, Plan: []byte(text)})
	}
	ref := tickets.Ref{RunID: "run_good", Path: verifyPath, Attempt: 1}
	cases := map[string]struct {
		a   slowtool.Answering
		ref tickets.Ref
	}{
		"a load":          {answering(broken{Store: held, load: errDown}), ref},
		"a save":          {answering(broken{Store: held, save: errDown}), ref},
		"a garbled plan":  {answering(held), tickets.Ref{RunID: "run_garbled", Path: verifyPath}},
		"a broken schema": {answering(held), tickets.Ref{RunID: "run_bad", Path: verifyPath}},
	}
	for name, c := range cases {
		if _, err := c.a.Answer(c.ref, map[string]any{}); err == nil || errors.Is(err, tickets.ErrGone) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	if _, err := answering(broken{Store: held, answers: errDown}).Answer(ref, nil); !errors.Is(err, errDown) {
		t.Errorf("a broken answers read gave %v", err)
	}
	if err := answering(broken{Store: held, answers: errDown}).Redeliver("run_good"); !errors.Is(err, errDown) {
		t.Errorf("a broken redelivery read gave %v", err)
	}
	if err := answering(broken{Store: held, held: errDown}).Resume(); !errors.Is(err, errDown) {
		t.Errorf("a broken held answers list gave %v", err)
	}
	if err := answering(broken{Store: held, lapsed: errDown}).Resume(); !errors.Is(err, errDown) {
		t.Errorf("a broken lapsed list gave %v", err)
	}
}

func TestAC118AnAnswerIsKeptDeliveredAndGivenAgainOnResume(t *testing.T) {
	held := memory.New()
	text := `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"verify","kind":"tool","tool":"v","access":"read",` +
		`"slow":true,"deadline":"1h","output":{"type":"object","properties":{"ok":{"type":"boolean"}}}}]}`
	_ = held.CreateRun(store.Run{ID: runOne, Status: store.RunWaiting, Plan: []byte(text)})
	_ = held.CreateRun(store.Run{ID: "run_2", Status: store.RunRunning, Plan: []byte(text)})
	_ = held.CreateRun(store.Run{ID: "run_3", Status: store.RunCompleted, Plan: []byte(text)})
	delivered, driven := []string{}, []string{}
	a := answering(held)
	a.Deliver = func(runID, event string, _ any) error {
		delivered = append(delivered, runID+" "+event)
		return nil
	}
	a.Drive = func(runID string) { driven = append(driven, runID) }
	ref := tickets.Ref{RunID: runOne, Path: verifyPath, Attempt: 1}
	var refused *tickets.Refused
	if _, err := a.Answer(ref, map[string]any{"ok": "no"}); !errors.As(err, &refused) || refused.Fields[0] != "/ok" {
		t.Errorf("a refused answer gave %v", err)
	}
	if first, err := a.Answer(ref, map[string]any{"ok": true}); !first || err != nil {
		t.Errorf("the first answer gave %v %v", first, err)
	}
	if first, _ := a.Answer(ref, map[string]any{"ok": false}); first {
		t.Error("a second answer was first")
	}
	goneAndResumed(t, a, &delivered, &driven)
}

func goneAndResumed(t *testing.T, a slowtool.Answering, delivered, driven *[]string) {
	t.Helper()
	for name, gone := range map[string]tickets.Ref{
		"an ended run": {RunID: "run_3", Path: verifyPath}, "no step": {RunID: runOne, Path: "other"},
	} {
		if _, err := a.Answer(gone, nil); !errors.Is(err, tickets.ErrGone) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	if err := a.Resume(); err != nil {
		t.Fatal(err)
	}
	if len(*delivered) != 2 || (*delivered)[1] != "run_1 ticket:verify#1" || len(*driven) != 1 || (*driven)[0] != "run_2" {
		t.Errorf("delivered %v driven %v", *delivered, *driven)
	}
	a.Free = func(string) bool { return false }
	*driven = nil
	_ = a.Resume()
	if len(*driven) != 0 {
		t.Error("a run another guard drives was driven again")
	}
}

func TestFR27ResumePagesEveryLapsedRunAndEveryHeldAnswerAndLogsOneThatFails(t *testing.T) {
	held := memory.New()
	for i := range slowtool.Batch + 1 {
		_ = held.CreateRun(store.Run{ID: fmt.Sprintf("run_%03d", i), Status: store.RunRunning})
		_ = held.CreateRun(store.Run{ID: fmt.Sprintf("wait_%03d", i), Status: store.RunWaiting})
		answer := store.TicketAnswer{RunID: fmt.Sprintf("wait_%03d", i), Path: verifyPath, Attempt: 1}
		_, _, _ = held.SaveTicketAnswer(answer)
	}
	_ = held.SaveStep("wait_000", verifyPath, store.StepResult{Status: events.StatusDone, Attempt: 1})
	driven, failed := 0, []string{}
	a := answering(held)
	a.Drive = func(string) { driven++ }
	a.Deliver = func(string, string, any) error { return errDown }
	a.Failed = func(runID string, _ error) { failed = append(failed, runID) }
	if err := a.Resume(); err != nil {
		t.Fatalf("a pass with answers that cannot be given gave %v", err)
	}
	if driven != slowtool.Batch+1 || len(failed) != slowtool.Batch || failed[0] != "wait_001" {
		t.Errorf("drove %d runs and failed %d answers from %v", driven, len(failed), failed[:1])
	}
}

func TestINV3AnAnswerCountsOnlyForTheAttemptItsStepWaitsOn(t *testing.T) {
	held := memory.New()
	text := `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"verify","kind":"tool","tool":"v","access":"read",` +
		`"slow":true,"deadline":"1h"}]}`
	_ = held.CreateRun(store.Run{ID: runOne, Status: store.RunWaiting, Plan: []byte(text)})
	delivered := 0
	a := answering(held)
	a.Deliver = func(string, string, any) error {
		delivered++
		return nil
	}
	ref := tickets.Ref{RunID: runOne, Path: verifyPath, Attempt: 2}
	for name, saved := range map[string]store.StepResult{
		"a step that ended":         {Status: events.StatusDone, Attempt: 2},
		"a step on another attempt": {Status: events.StatusWaiting, Attempt: 1, Awaiting: slowtool.Event(verifyPath, 1)},
	} {
		_ = held.SaveStep(runOne, verifyPath, saved)
		if _, err := a.Answer(ref, true); !errors.Is(err, tickets.ErrGone) {
			t.Errorf("an answer to %s gave %v", name, err)
		}
	}
	_ = held.SaveStep(runOne, verifyPath, store.StepResult{Status: events.StatusFailed, Attempt: 1})
	if first, err := a.Answer(ref, true); !first || err != nil {
		t.Errorf("an early answer of the retry gave %v %v", first, err)
	}
	_ = held.SaveStep(runOne, verifyPath, store.StepResult{Status: events.StatusDone, Attempt: 2})
	if err := a.Redeliver(runOne); err != nil || delivered != 1 {
		t.Errorf("a delivered answer was given again: %d %v", delivered, err)
	}
}

func now() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }

// AC-5 AC-15: under Pause and Emergency stop an answer is kept and not delivered; it is given once its run may go on.
func TestAC5AC15AKeptAnswerIsNotDeliveredWhileAControlKeepsIt(t *testing.T) {
	held := memory.New()
	text := `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"verify","kind":"tool","tool":"v","access":"read",` +
		`"slow":true,"deadline":"1h"}]}`
	_ = held.CreateRun(store.Run{ID: runOne, Status: store.RunWaiting, Plan: []byte(text)})
	delivered, keeps := 0, true
	a := answering(held)
	a.Keeps = func() bool { return keeps }
	a.Deliver = func(string, string, any) error {
		delivered++
		return nil
	}
	ref := tickets.Ref{RunID: runOne, Path: verifyPath, Attempt: 1}
	if first, err := a.Answer(ref, map[string]any{}); !first || err != nil {
		t.Fatalf("the answer gave %v %v", first, err)
	}
	if delivered != 0 {
		t.Errorf("a kept answer was delivered %d times", delivered)
	}
	keeps = false
	if err := a.Redeliver(runOne); err != nil || delivered != 1 {
		t.Errorf("once let go the answer was delivered %d times (%v)", delivered, err)
	}
}
