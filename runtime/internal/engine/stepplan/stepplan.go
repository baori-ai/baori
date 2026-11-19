// Package stepplan holds the pure helpers the engine reads a plan step with: what it reads, whether it is a group or
// holds a gate, how often and how long it is tried, and how its output is unwrapped. It imports nothing of the engine.
package stepplan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	approvalrules "github.com/baori-ai/baori/runtime/internal/store/approval"
)

// DeclaredReads gives the reads a step states before it runs: a gate's condition reads.
func DeclaredReads(s *plan.Step) []string {
	if s.Kind == plan.KindGate && s.Condition != nil {
		return s.Condition.Reads
	}
	return nil
}

// IsContainer tells whether a step kind runs a list of children.
func IsContainer(stepKind string) bool {
	return stepKind == plan.KindParallel || stepKind == plan.KindSequence
}

// HoldsGate tells whether a group has a gate among what it would run: its children and sub-agent plans at any depth,
// with their fallbacks. When its condition cannot be evaluated nothing can say that gate does not apply, so the group
// counts as a gate that could not be evaluated (D-01M6JXJ71FHQZGPMPTPGKEXP2W). Its own fallback is left out: that still
// runs, gate and all, when the group fails.
func HoldsGate(s *plan.Step) bool {
	held := false
	visit := func(_ string, inside *plan.Step) { held = held || inside.Kind == plan.KindGate }
	plan.Walk(&plan.Plan{Steps: s.Steps}, visit)
	if s.Plan != nil {
		plan.Walk(s.Plan, visit)
	}
	return held
}

// HoldsGateOrFallback tells whether a step is a gate or has one among what it may run, its fallbacks included.
func HoldsGateOrFallback(s *plan.Step) bool {
	held := false
	plan.Walk(&plan.Plan{Steps: []plan.Step{*s}}, func(_ string, inside *plan.Step) {
		held = held || inside.Kind == plan.KindGate
	})
	return held
}

// WithTimeout bounds one try of a step by its timeout, when it has one.
func WithTimeout(ctx context.Context, s *plan.Step) (context.Context, context.CancelFunc) {
	limit := Timeout(s)
	if limit == 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, limit)
}

// Tries is how many times a step may be tried.
func Tries(s *plan.Step) int {
	if s.Retry != nil && s.Retry.Tries > 1 {
		return s.Retry.Tries
	}
	return 1
}

// Timeout is how long one try of a step may take, zero for no limit.
func Timeout(s *plan.Step) time.Duration {
	if s.Retry != nil && !s.Retry.Timeout.IsZero() {
		return s.Retry.Timeout.Value
	}
	return s.Timeout.Value
}

// Unwrap gives the field of a step's output its unwrap names, or the output as it is when it names none.
func Unwrap(s *plan.Step, output any) (any, error) {
	if s.Unwrap == "" {
		return output, nil
	}
	object, ok := output.(map[string]any)
	if ok {
		if value, found := object[s.Unwrap]; found {
			return value, nil
		}
	}
	return nil, fmt.Errorf("step %s has no field %s in its output", s.ID, s.Unwrap)
}

// Unordered gives the fields an answered approval changed that have no order, none for no answer.
func Unordered(answered *store.Approval) []string {
	if answered == nil {
		return nil
	}
	return approvalrules.Unordered(answered)
}

// Final tells whether a run status is one a run never leaves.
func Final(status string) bool {
	return status == store.RunCompleted || status == store.RunStopped || status == store.RunFailed ||
		status == store.RunSkipped
}

// The sizes in bytes of the random ids the engine makes: run, approval and operation ids, trace ids and span ids.
const (
	IDSize    = 13
	TraceSize = 16
	SpanSize  = 8
)

// RandomIDs gives random ids from the system's random source.
type RandomIDs struct{}

// Hex gives random bytes as hex.
func (RandomIDs) Hex(size int) string {
	buffer := make([]byte, size)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

// Waited is how long a wait step lasts from a moment, what its wait.started value says of it, and what it gives back.
type Waited struct {
	Length time.Duration
	Value  map[string]any
	Text   string
}

// Wait reads a wait step's for or until from the given moment.
func Wait(s *plan.Step, path string, now time.Time) (Waited, error) {
	switch {
	case !s.For.IsZero():
		return Waited{Length: s.For.Value, Value: map[string]any{"for": s.For.Text}, Text: s.For.Text}, nil
	case s.Until != "":
		until, err := time.Parse(time.RFC3339, s.Until)
		if err != nil {
			return Waited{}, fmt.Errorf("step %s has an until that is not a date and time: %w", path, err)
		}
		return Waited{Length: until.Sub(now), Value: map[string]any{"until": until.UnixMilli()}, Text: s.Until}, nil
	default:
		return Waited{}, fmt.Errorf("step %s is a wait with neither for nor until", path)
	}
}

// Backoff waits through sleep the step's backoff after its done-th try, or gives the context's error when the step
// has none.
func Backoff(ctx context.Context, sleep func(context.Context, time.Duration) error, s *plan.Step, done int) error {
	if s.Retry == nil || len(s.Retry.Backoff) == 0 {
		return ctx.Err()
	}
	seconds := s.Retry.Backoff[min(done-1, len(s.Retry.Backoff)-1)]
	return sleep(ctx, time.Duration(seconds*float64(time.Second)))
}

// TryOnce runs one try of a step's work, bounded by the step's timeout.
func TryOnce[T any](ctx context.Context, s *plan.Step, attempt func(context.Context) (T, error)) (T, error) {
	bounded, cancel := WithTimeout(ctx, s)
	defer cancel()
	return attempt(bounded)
}

// shortenedWait is how long any wait lasts in fakes mode.
const shortenedWait = 2 * time.Second

// WaitLength is how long a wait of d lasts: at most shortenedWait in fakes mode.
func WaitLength(fakes bool, d time.Duration) time.Duration {
	if fakes {
		return min(d, shortenedWait)
	}
	return d
}

// OtherwiseOrStop is what a gate does when its condition does not hold: its own line, or stop.
func OtherwiseOrStop(s *plan.Step) *plan.FailureAction {
	if s.Otherwise == nil {
		return &plan.FailureAction{Action: "stop"}
	}
	return s.Otherwise
}
