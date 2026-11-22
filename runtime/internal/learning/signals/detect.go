package signals

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Read is what one finished run shows: its signals, whether it ended well, whether it passed its checks, and the
// people who stepped in, by role, held only to be counted.
type Read struct {
	Signals    []learning.Signal
	EndedWell  bool
	ChecksOK   bool
	People     map[string][]string
	AIOutputs  map[string]string
	CostMicros int64
	Seconds    float64
}

type planShape struct {
	kinds     map[string]string
	fallbacks map[string]bool
}

func shapeOf(raw []byte) planShape {
	shape := planShape{kinds: map[string]string{}, fallbacks: map[string]bool{}}
	if len(raw) == 0 {
		return shape
	}
	decoded, err := plan.Decode(bytes.NewReader(raw))
	if err != nil {
		return shape
	}
	plan.Walk(decoded, func(path string, step *plan.Step) {
		shape.kinds[path] = step.Kind
		if step.OrUse != nil {
			shape.fallbacks[plan.Join(path, step.OrUse.ID)] = true
		}
	})
	return shape
}

// KindsOf gives the kind of every step of a run's plan by its plan path, empty when the plan is not readable.
func KindsOf(raw []byte) map[string]string {
	return shapeOf(raw).kinds
}

// Finished says whether a run's status is one a scan reads.
func Finished(status string) bool {
	return status == store.RunCompleted || status == store.RunFailed || status == store.RunStopped
}

// EndedWell is the owner's rule M-4: the run finished, passed its checks and no person stepped in.
func EndedWell(row store.RunRow, run store.Run, steps []store.StepResult) bool {
	return Detect(row, run, steps).EndedWell
}

func digestOf(output any) string {
	data, _ := json.Marshal(output)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

func changed(answered *store.Approval) bool {
	for _, answer := range answered.Answers {
		if len(answer.Change) > 0 {
			return true
		}
	}
	return false
}

func personOf(answer store.Answer) string {
	if answer.Person != "" {
		return answer.Person
	}
	return answer.By
}

type reader struct {
	read       Read
	row        store.RunRow
	shape      planShape
	at         time.Time
	steppedIn  bool
	outOfScope bool
}

func (d *reader) add(kind learning.SignalKind, step, code string) {
	d.read.Signals = append(d.read.Signals, learning.Signal{
		Agent: d.row.Agent, Kind: kind, Run: d.row.ID, Step: step,
		Code: code, At: d.at,
	})
}

func (d *reader) answered(path string, approval *store.Approval) {
	d.steppedIn = true
	d.add(learning.SignalHandOver, path, "")
	if changed(approval) {
		d.add(learning.SignalApproverChanged, path, "")
	}
	for _, answer := range approval.Answers {
		role := answer.Slot
		if role == "" {
			role = "approver"
		}
		d.read.People[role] = append(d.read.People[role], personOf(answer))
	}
}

func (d *reader) step(step store.StepResult) {
	path := plan.StepPathOf(step.Path)
	d.outOfScope = d.outOfScope || strings.Contains(step.Error, OutOfScopeCode)
	if step.Answered != nil {
		d.answered(path, step.Answered)
	}
	if d.shape.fallbacks[path] {
		d.add(learning.SignalFallback, path, "")
	}
	stopped := step.Status == events.StatusFailed || step.Status == events.StatusStopped
	if d.shape.kinds[path] == plan.KindGate && stopped {
		d.read.ChecksOK = false
		d.add(learning.SignalFailedCheck, path, "")
	}
	if d.shape.kinds[path] == plan.KindAI && step.Status == events.StatusDone {
		d.read.AIOutputs[path] = digestOf(step.Output)
	}
}

// Detect reads one finished run and its step results into signals, with no model and from the run alone: a failure, a
// hand-over to a person, a fallback that ran, an approver who changed a value, a failed check and an out-of-scope
// question. A step is named by its plan path.
func Detect(row store.RunRow, run store.Run, steps []store.StepResult) Read {
	d := &reader{row: row, shape: shapeOf(run.Plan), at: row.Finished, read: Read{
		People:    map[string][]string{},
		AIOutputs: map[string]string{}, ChecksOK: true, CostMicros: int64(row.Cost.Amount*1e6 + 0.5),
	}}
	if d.at.IsZero() {
		d.at = row.Created
	}
	if !row.Finished.IsZero() {
		d.read.Seconds = row.Finished.Sub(row.Created).Seconds()
	}
	if row.Status == store.RunFailed {
		d.add(learning.SignalFailure, "", row.ErrorCode)
	}
	d.outOfScope = row.ErrorCode == OutOfScopeCode
	for _, step := range steps {
		d.step(step)
	}
	if d.outOfScope {
		d.add(learning.SignalOutOfScope, "", OutOfScopeCode)
	}
	d.read.EndedWell = row.Status == store.RunCompleted && d.read.ChecksOK && !d.steppedIn
	return d.read
}
