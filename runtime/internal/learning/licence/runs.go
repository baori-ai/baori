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

// keepAhead is the furthest one reading may move the kept time past the later of the time kept and the newest licence
// issue vouched for: a day past the longest licence. A wrong future time read once moves the kept time on by no more,
// and every licence held by then still reads as ended.
const keepAhead = (MaxDays + 1) * day

// vouchSkew is how far the clock may run past the issue time of a newer licence Egret signed before it reads as set
// by a wrong future time.
const vouchSkew = time.Hour

// Clock is the one clock every licence is judged on (AF-D169). It never runs back: a time before the latest one it
// has seen reads as that latest time, so setting the server's clock back never revives an expired licence. The latest
// time is kept in the licence folder, so a restart does not forget it. Only a newer licence Egret signed brings it
// back, and only when it ran far past that licence's issue time (Vouch).
type Clock struct {
	now     func() time.Time
	dir     string
	mu      sync.Mutex
	seen    time.Time
	kept    time.Time
	vouched time.Time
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
	if at.Sub(c.kept) >= keepEvery {
		c.keep(c.capped(at))
	}
	return at
}

// Vouch takes the issue time of a newer licence Egret signed as a time already passed. When the clock has run more
// than vouchSkew past it while the system clock reads earlier, a wrong future time was read: the clock comes back to
// the later of the system time and the issue time, and keeps that. A clock set back is never brought back this way,
// only a newer signed licence moves it, and every licence before that one stays ended.
func (c *Clock) Vouch(issued time.Time) {
	issued = issued.UTC()
	at := c.now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if issued.After(c.vouched) {
		c.vouched = issued
	}
	if !at.Before(c.seen) || c.seen.Sub(issued) <= vouchSkew {
		return
	}
	if at.Before(issued) {
		at = issued
	}
	c.seen = at
	c.keep(at)
}

// capped is the time a reading may keep: at most keepAhead past the later of the time kept and the newest issue
// vouched for. With no time kept yet, the reading is kept as it is.
func (c *Clock) capped(at time.Time) time.Time {
	from := c.kept
	if c.vouched.After(from) {
		from = c.vouched
	}
	if from.IsZero() || at.Sub(from) <= keepAhead {
		return at
	}
	return from.Add(keepAhead)
}

// keep writes the time in the licence folder, when there is one.
func (c *Clock) keep(at time.Time) {
	if c.dir == "" {
		return
	}
	if writeIn(c.dir, clockFile, []byte(at.Format(time.RFC3339Nano))) == nil {
		c.kept = at
	}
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
