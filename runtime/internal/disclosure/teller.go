package disclosure

import (
	"bytes"
	"fmt"
	"iter"
	"log/slog"
	"maps"
	"time"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Remembered is how long a conversation's first contact is proved by the run that made it. After it the agent says the
// sentence again.
const Remembered = 30 * 24 * time.Hour

// The two proofs of a conversation: the run whose answer carried the sentence and the run whose message did.
const (
	scopeAnswer  = "disclosure-answer"
	scopeMessage = "disclosure-message"
)

// Store is what proves a first contact: the run a conversation's key names and what that run kept.
type Store interface {
	Repeat(scope, key string, now time.Time) (store.Repeat, bool, error)
	SaveRepeat(record store.Repeat) error
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// Teller decides, for one agent run, whether a message opens with the sentence.
type Teller struct {
	Store  Store
	Tools  *connections.Tools
	Now    func() time.Time
	Logger *slog.Logger
}

// Writing is one write about to be mapped or sent: its run, the plan it runs, its path and its input. Saved goes
// through the run's results and Approved gives the inputs people approved for it; both are asked only for a message.
type Writing struct {
	Run      store.Run
	Top      *plan.Plan
	Path     string
	Input    any
	Saved    iter.Seq2[string, store.StepResult]
	Approved func() []map[string]any
}

// Opening is what a new run carries for the app that called it, empty when an earlier run of the same conversation
// completed with it. A caller that names no conversation proves nothing, so its run carries it.
func (t Teller) Opening(top *plan.Plan, run store.Run) string {
	sentence := Sentence(top)
	if sentence == "" || t.runOf(scopeAnswer, run) != "" {
		return ""
	}
	return sentence
}

// Told gives a write's input as it is approved and sent: with the sentence at its top when this is the first message of
// the conversation, or when nothing proves it is not. What a person approved settles it, so the sent bytes are theirs.
func (t Teller) Told(w Writing) any {
	tool, _ := t.toolAt(w.Top, w.Path)
	said, ok := messageOf(tool, w.Input, Sentence(w.Top))
	if !ok {
		return w.Input
	}
	for _, approved := range w.Approved() {
		if held, isMessage := messageOf(tool, approved, Sentence(w.Top)); isMessage {
			if held.told() {
				return said.opened()
			}
			return w.Input
		}
	}
	to := conversation(tool, said.input)
	if t.saidIn(w.Top, w.Saved, to) || t.saidBefore(w.Run, to) {
		return w.Input
	}
	return said.opened()
}

// Row is the line an approval shows a person above everything else when the message it binds opens with the sentence.
func (t Teller) Row(top *plan.Plan, path string, input map[string]any) (map[string]any, bool) {
	sentence := Sentence(top)
	tool, _ := t.toolAt(top, path)
	said, ok := messageOf(tool, input, sentence)
	if !ok || !said.told() {
		return nil, false
	}
	return map[string]any{"label": "Message starts with", "names": []any{}, "text": sentence}, true
}

// Shown lays Row over a copy of an approval's shown values, under the rows of who the message goes to.
func (t Teller) Shown(top *plan.Plan, path string, shows, input map[string]any) map[string]any {
	row, ok := t.Row(top, path, input)
	if !ok {
		return shows
	}
	shown := maps.Clone(shows)
	if shown == nil {
		shown = map[string]any{}
	}
	rows, _ := shown[connections.AddresseesKey].([]any)
	shown[connections.AddresseesKey] = append(append(make([]any, 0, len(rows)+1), rows...), row)
	return shown
}

// Dropped refuses a person's change that takes the sentence out of a message they were asked to approve, or that sends
// a private note to a person without it. A message they make private needs none.
func (t Teller) Dropped(top *plan.Plan, approval store.Approval, change map[string]any) error {
	sentence := Sentence(top)
	tool, _ := t.toolAt(top, approval.Binds)
	if tool.Says == nil || sentence == "" || len(change) == 0 {
		return nil
	}
	final := bind.Apply(approval.Proposed, change)
	before, wasMessage := messageOf(tool, approval.Proposed, sentence)
	after, isMessage := messageOf(tool, final, sentence)
	untold := wasMessage && !before.told()
	private := !reaches(tool.Says, final)
	if untold || private || (isMessage && after.told()) {
		return nil
	}
	return fmt.Errorf("%w: %s must start with %q", store.ErrNotChangeable, tool.Says.Field, sentence)
}

// Sent keeps this run as the proof of its conversation once a message that opens with the sentence went out.
func (t Teller) Sent(w Writing) {
	tool, _ := t.toolAt(w.Top, w.Path)
	if said, ok := messageOf(tool, w.Input, Sentence(w.Top)); ok && said.told() {
		t.keep(scopeMessage, w.Run)
	}
}

// Answered keeps this run as the proof of its conversation once it completed with the sentence on it.
func (t Teller) Answered(run store.Run) {
	if run.Disclosure != "" {
		t.keep(scopeAnswer, run)
	}
}

func (t Teller) toolAt(top *plan.Plan, path string) (connections.Tool, bool) {
	step := planpath.StepAt(top, path)
	if step == nil || step.Kind != plan.KindTool {
		return connections.Tool{}, false
	}
	return t.Tools.Find(step.Tool)
}

// nameAt is the grant name of the tool a write calls.
func (t Teller) nameAt(w Writing) string { return planpath.StepAt(w.Top, w.Path).Tool }

// saidIn says whether a finished message of a run told the same people.
func (t Teller) saidIn(top *plan.Plan, saved iter.Seq2[string, store.StepResult], to string) bool {
	for path, res := range saved {
		if res.Status != events.StatusDone {
			continue
		}
		tool, _ := t.toolAt(top, path)
		said, ok := messageOf(tool, res.Input, Sentence(top))
		if ok && said.told() && conversation(tool, said.input) == to {
			return true
		}
	}
	return false
}

func (t Teller) saidBefore(run store.Run, to string) bool {
	earlier := t.runOf(scopeMessage, run)
	if earlier == "" || earlier == run.ID {
		return false
	}
	before, steps, err := t.Store.LoadRun(earlier)
	if err != nil {
		return false
	}
	top, err := plan.Decode(bytes.NewReader(before.Plan))
	return err == nil && t.saidIn(top, byPath(steps), to)
}

func byPath(steps []store.StepResult) iter.Seq2[string, store.StepResult] {
	return func(yield func(string, store.StepResult) bool) {
		for _, step := range steps {
			if !yield(step.Path, step) {
				return
			}
		}
	}
}

// runOf gives the run that proves a conversation, empty when none does or the store cannot say.
func (t Teller) runOf(scope string, run store.Run) string {
	found, held, err := t.Store.Repeat(scope, keyOf(run), t.Now())
	if err != nil || !held {
		return ""
	}
	return found.RunID
}

func (t Teller) keep(scope string, run store.Run) {
	key := keyOf(run)
	err := t.Store.SaveRepeat(store.Repeat{
		Scope: scope, Key: key, Digest: key, RunID: run.ID, Expires: t.Now().Add(Remembered),
	})
	if err != nil {
		t.Logger.Error("a first contact could not be kept, so the agent says again that it is an AI",
			slog.String("runId", run.ID), slog.Any("error", err))
	}
}

// keyOf names a conversation by a digest of its agent and thread, so no thread id a caller chose is kept.
func keyOf(run store.Run) string {
	digest, _ := bind.Digest([]any{run.Agent, run.ThreadID})
	return digest
}
