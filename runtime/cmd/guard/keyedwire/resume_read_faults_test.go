package keyedwire

import (
	"fmt"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The calls of the run database one of which fails.
const (
	callLoad   = "LoadRun"
	callUpdate = "UpdateRun"
	callSave   = "SaveStep"
)

// passing is a run database that fails one call, the nth of its name after an approval was answered, and works again.
type passing struct {
	store.Store
	mu       sync.Mutex
	call     string
	nth      int
	answered bool
}

func (p *passing) fault(call string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.answered || call != p.call {
		return nil
	}
	if p.nth--; p.nth != 0 {
		return nil
	}
	return errAway
}

func (p *passing) AnswerApproval(id string, answer store.Answer) (store.Approval, error) {
	taken, err := p.Store.AnswerApproval(id, answer)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answered = p.answered || err == nil
	return taken, err
}

func (p *passing) LoadRun(id string) (store.Run, []store.StepResult, error) {
	if err := p.fault(callLoad); err != nil {
		return store.Run{}, nil, err
	}
	return p.Store.LoadRun(id)
}

func (p *passing) UpdateRun(run store.Run) error {
	if err := p.fault(callUpdate); err != nil {
		return err
	}
	return p.Store.UpdateRun(run)
}

func (p *passing) SaveStep(id, path string, result store.StepResult) error {
	if err := p.fault(callSave); err != nil {
		return err
	}
	return p.Store.SaveStep(id, path, result)
}

// works ends the faults of the town's run database.
func (o *town) works() {
	if held, faulty := o.runs.(*passing); faulty {
		held.mu.Lock()
		defer held.mu.Unlock()
		held.call = ""
	}
}

// everyFault runs a check once for each call an answer can fail at.
func everyFault(t *testing.T, calls map[string]int, check func(t *testing.T, o *town)) {
	t.Helper()
	for call, most := range calls {
		for nth := 1; nth <= most; nth++ {
			t.Run(fmt.Sprintf("%s %d", call, nth), func(t *testing.T) {
				o := newTown(t)
				o.runs = &passing{Store: o.runs, call: call, nth: nth}
				check(t, o)
			})
		}
	}
}

// One read or write of the run database that fails after a person answered never lets the live version go on with a run
// of another version, and never loses it: a later sweep hands it over once and its own version finishes it once.
//
// @obligation AC-105
func TestAC105OneFailedReadOrWriteNeitherLosesARunNorLetsAnotherVersionFinishIt(t *testing.T) {
	faults := map[string]int{callLoad: 6, callUpdate: 1, callSave: 1}
	everyFault(t, faults, func(t *testing.T, o *town) {
		t.Helper()
		one := o.publish("1", firstDigest, schemaNow)
		run, approval := o.waiting(one)
		two := o.publish("2", secondDigest, schemaNow)
		_, _ = two.e.Answer(approval, approved())
		two.e.Wait()
		two.sweep(t, 3)
		asked, names := o.lambda.seen()
		if len(asked) != 1 || asked[0] != "1" || len(two.worker.Calls()) != 0 {
			t.Fatalf("AC-105 invoked %v and version 2 called %v; the run is %s", asked, two.worker.Calls(),
				o.run(run).Status)
		}
		if err := one.hands.Keyed()[wakes.ResumePrefix](t.Context(), names[0]); err != nil {
			t.Fatal(err)
		}
		one.e.Wait()
		o.works()
		two.sweep(t, 1)
		if _, again := o.lambda.seen(); len(again) > 1 {
			if err := one.hands.Keyed()[wakes.ResumePrefix](t.Context(), again[1]); err != nil {
				t.Fatal(err)
			}
			one.e.Wait()
		}
		if calls := two.worker.Calls(); len(calls) != 0 {
			t.Fatalf("AC-105 version 2 called %v", calls)
		}
		one.finishedOnce(t, o, run)
	})
}

// A run of the live version itself is not lost either.
//
// @obligation AC-105
func TestAC105OneFailedReadOrWriteLeavesARunOfItsOwnVersionToTheNextSweep(t *testing.T) {
	everyFault(t, map[string]int{callLoad: 4, callSave: 1}, func(t *testing.T, o *town) {
		t.Helper()
		one := o.publish("1", firstDigest, schemaNow)
		run, approval := o.waiting(one)
		_, _ = one.e.Answer(approval, approved())
		one.e.Wait()
		one.sweep(t, 3)
		o.works()
		one.finishedOnce(t, o, run)
	})
}

// sweep does so many sweeps, each ended before the next.
func (v version) sweep(t *testing.T, times int) {
	t.Helper()
	for range times {
		if err := v.e.ResumeLapsed(); err != nil {
			t.Logf("a sweep said %v", err)
		}
		v.e.Wait()
	}
}

func (v version) finishedOnce(t *testing.T, o *town, run string) {
	t.Helper()
	sent := len(v.worker.CallsTo("/execute", "send"))
	if got := o.run(run); got.Status != store.RunCompleted || got.FunctionVersion != v.hands.Own.FunctionVersion ||
		sent != 1 {
		t.Fatalf("AC-105 the run is %s on version %s after %d sends", got.Status, got.FunctionVersion, sent)
	}
}
