package licence

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrRefused marks a store-agent run the licence refused; match it with errors.Is.
var ErrRefused = errors.New("the store agent's licence refused the run")

// RefusedError is a store-agent run the licence refused: the agent, the reason code and the plain next step.
type RefusedError struct {
	Agent    string
	Reason   string
	Sentence string
}

// Error gives the plain next step.
func (e *RefusedError) Error() string {
	return e.Sentence
}

// Is matches ErrRefused.
func (e *RefusedError) Is(target error) bool {
	return target == ErrRefused
}

// clockFile holds the latest time the clock has seen, in the licence folder. It is not an agent's name, so it is never
// read as a licence.
const clockFile = ".clock"

// keepEvery is how far the clock moves on before the time it has seen is written again.
const keepEvery = time.Minute

// Clock is the one clock every licence is judged on (AF-D169). It never runs back: a time before the latest one it
// has seen reads as that latest time, so setting the server's clock back never revives an expired licence. The latest
// time is kept in the licence folder, so a restart does not forget it.
type Clock struct {
	now  func() time.Time
	dir  string
	mu   sync.Mutex
	seen time.Time
	kept time.Time
}

// NewClock gives the licence clock over now, keeping the latest time it has seen in dir. A nil now is the system
// clock; an empty dir keeps the latest time in memory only.
func NewClock(now func() time.Time, dir string) *Clock {
	if now == nil {
		now = time.Now
	}
	c := &Clock{now: now, dir: dir}
	if dir == "" {
		return c
	}
	if raw, err := readIn(dir, clockFile); err == nil {
		if at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(raw))); err == nil {
			c.seen, c.kept = at.UTC(), at.UTC()
		}
	}
	return c
}

// Now gives the time on the licence clock: the time now, or the latest time seen when now is earlier.
func (c *Clock) Now() time.Time {
	at := c.now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if at.Before(c.seen) {
		return c.seen
	}
	c.seen = at
	if c.dir != "" && at.Sub(c.kept) >= keepEvery {
		if writeIn(c.dir, clockFile, []byte(at.Format(time.RFC3339Nano))) == nil {
			c.kept = at
		}
	}
	return at
}

// Runs is the licence check of store-agent runs, on one clock. Only an agent keys.json lists reads a licence; the
// customer's own agents never do. It can only refuse or stop a run, never start one.
type Runs struct {
	keys   KeyFile
	source Source
	mode   Mode
	clock  *Clock
}

// NewRuns gives the run check over the keys, the licence source and the clock, in one mode. A nil clock is the
// system clock, kept in memory.
func NewRuns(keys KeyFile, source Source, mode Mode, clock *Clock) *Runs {
	if clock == nil {
		clock = NewClock(nil, "")
	}
	return &Runs{keys: keys, source: source, mode: mode, clock: clock}
}

// RunsFrom is the run check as a guard runs it: the keys compiled in, the licence folder the settings name, ModeDev
// only under baori dev. The guard sets AdmitPlan to engine.Options.AdmitPlan and hands the check to the checkpoint
// with control.WithRunStops.
func RunsFrom(env func(string) string, dev bool, clock *Clock) *Runs {
	return NewRuns(keysOf(env), FolderFrom(env), modeOf(dev), clock)
}

// Store tells whether the agent is a store agent, listed in keys.json. Only a store agent reads a licence.
func (r *Runs) Store(agent string) bool {
	return slices.Contains(r.keys.StoreAgents(), agent)
}

// verdict judges the store agent's licence on the clock.
func (r *Runs) verdict(agent string) Verdict {
	checker := Checker{Agent: agent, Keys: r.keys, Source: r.source, Mode: r.mode}
	return checker.Check(context.Background(), r.clock.Now())
}

// AdmitPlan admits a new run, as engine.Options.AdmitPlan asks it. A customer's own agent is admitted without reading
// a licence. A store agent is admitted only when its licence reads open or problem now; closed, expired, badly signed,
// for another agent or missing refuses with the next step.
func (r *Runs) AdmitPlan(p *plan.Plan) error {
	if p == nil {
		return &RefusedError{Reason: ReasonShape, Sentence: "The run has no plan, so it cannot start."}
	}
	if !r.Store(p.Agent) {
		return nil
	}
	if verdict := r.verdict(p.Agent); !verdict.Run {
		return &RefusedError{Agent: p.Agent, Reason: verdict.Reason, Sentence: verdict.Next}
	}
	return nil
}

// StopsRun tells whether a running run of the agent stops at its next checkpoint, with the plain reason. Only a store
// agent whose licence no longer runs stops; a customer's own agent never reads a licence, so it never stops here.
func (r *Runs) StopsRun(agent string) (string, bool) {
	if !r.Store(agent) {
		return "", false
	}
	verdict := r.verdict(agent)
	return verdict.Next, !verdict.Run
}

// writeIn writes one file inside dir and never outside it, whole or not at all: a temporary file is written, synced
// and then renamed over the file. Each write has its own temporary name, so two writers never mix their bytes.
func writeIn(dir, name string, data []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	temp := "." + name + "." + rand.Text() + ".new"
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	err = errors.Join(err, file.Sync(), file.Close())
	if err == nil {
		err = root.Rename(temp, name)
	}
	if err != nil {
		_ = root.Remove(temp)
	}
	return err
}
