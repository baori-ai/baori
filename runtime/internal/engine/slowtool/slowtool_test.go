package slowtool_test

import (
	"context"
	"errors"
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
	if res.Status != events.StatusWaiting || res.Awaiting != "ticket:verify#2" || !res.Untrusted || res.Output != nil {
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
	runs, answers, save, load error
	waitingOnly               bool
}

func (b broken) Runs(status string) ([]store.Run, error) {
	if b.runs != nil && (status == store.RunWaiting || !b.waitingOnly) {
		return nil, b.runs
	}
	return b.Store.Runs(status)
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
	if err := answering(broken{Store: held, answers: errDown}).Resume(); !errors.Is(err, errDown) {
		t.Errorf("a broken answers read gave %v", err)
	}
	if err := answering(broken{Store: held, runs: errDown, waitingOnly: true}).Resume(); !errors.Is(err, errDown) {
		t.Errorf("a broken waiting list gave %v", err)
	}
	if err := answering(broken{Store: held, runs: errDown}).Resume(); err == nil {
		t.Error("a broken running list gave nothing")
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
	if len(*delivered) != 3 || (*delivered)[2] != "run_1 ticket:verify#1" || len(*driven) != 1 || (*driven)[0] != "run_2" {
		t.Errorf("delivered %v driven %v", *delivered, *driven)
	}
	a.Free = func(string) bool { return false }
	*driven = nil
	_ = a.Resume()
	if len(*driven) != 0 {
		t.Error("a run another guard drives was driven again")
	}
}

func now() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }
