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

// clockFile holds the latest time the clock has seen and its anchor, one per line, in the licence folder. It is not
// an agent's name, so it is never read as a licence.
const clockFile = ".clock"

// keepEvery is how far the clock moves on before the time it has seen is written again.
const keepEvery = time.Minute

// keepAhead is the furthest the clock ever reads past its anchor: a day past the longest licence. A wrong future time
// read any number of times moves the clock on by no more, and every licence held by then still reads as ended.
const keepAhead = (MaxDays + 1) * day

// vouchSkew is how far the clock may run past the issue time of a newer licence Egret signed before it reads as set
// by a wrong future time.
const vouchSkew = time.Hour

// Clock is the one clock every licence is judged on (AF-D169). It keeps an anchor, never ahead of the time it gives:
// the first time it read, then each time it read at or after the latest time it gave and within keepAhead of the
// anchor, and the issue time of each newer licence Egret signed (Vouch). A time read further ahead is a wrong future
// time: the clock reads keepAhead past the anchor at most. A time earlier than the latest time it gave reads as that
// time or the anchor, whichever is later. In both cases the anchor moves on by the time that really passed, read on
// the process's own monotonic clock that a change of system time never moves. So a clock set back keeps moving on at
// real speed and a licence still ends on time, a wrong future time moves the clock at most keepAhead ahead, and a clock
// that read a wrong future time comes back once the system time is right. The latest time and the anchor are kept in
// the licence folder, so a restart does not forget them.
type Clock struct {
	now     func() time.Time
	elapsed func() time.Duration
	dir     string
	mu      sync.Mutex
	seen    time.Time
	kept    time.Time
	anchor  time.Time
	// mono is the reading of elapsed when the anchor was last moved on by the time that passed.
	mono time.Duration
}

// NewClock gives the licence clock over now, keeping the latest time it gave and its anchor in dir. A nil now is the
// system clock; an empty dir keeps them in memory only. The time that really passed is read on the process's
// monotonic clock.
func NewClock(now func() time.Time, dir string) *Clock {
	return NewClockWith(now, nil, dir)
}

// NewClockWith is NewClock with the monotonic time that really passed read from elapsed, which must never run back;
// nil is the time since the clock was made, on the process's monotonic clock. A test drives it to pass time the
// system clock does not show.
func NewClockWith(now func() time.Time, elapsed func() time.Duration, dir string) *Clock {
	if now == nil {
		now = time.Now
	}
	if elapsed == nil {
		made := time.Now()
		elapsed = func() time.Duration { return time.Since(made) }
	}
	c := &Clock{now: now, elapsed: elapsed, dir: dir, mono: elapsed()}
	if dir != "" {
		c.load()
	}
	return c
}

// load reads the time kept and the anchor from the licence folder. An anchor ahead of the time kept, or none, is the
// time kept.
func (c *Clock) load() {
	raw, err := readIn(c.dir, clockFile)
	if err != nil {
		return
	}
	lines := strings.Fields(string(raw))
	if len(lines) == 0 {
		return
	}
	at, err := time.Parse(time.RFC3339Nano, lines[0])
	if err != nil {
		return
	}
	c.seen, c.kept, c.anchor = at.UTC(), at.UTC(), at.UTC()
	if len(lines) > 1 {
		if anchor, err := time.Parse(time.RFC3339Nano, lines[1]); err == nil && !anchor.After(at) {
			c.anchor = anchor.UTC()
		}
	}
}

// Now gives the time on the licence clock: the time now within keepAhead of the anchor, or that bound past it, and
// never earlier than the anchor moved on by the time that really passed.
func (c *Clock) Now() time.Time {
	at := c.now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	passed := c.passed()
	switch {
	case c.anchor.IsZero():
		c.anchor = at
	case at.After(c.anchor.Add(passed + keepAhead)):
		c.anchor = c.anchor.Add(passed)
		at = later(c.seen, c.anchor.Add(keepAhead))
	case !at.Before(c.seen):
		c.anchor = at
	default:
		c.anchor = c.anchor.Add(passed)
		at = later(at, c.anchor)
	}
	c.seen = at
	if at.Sub(c.kept) >= keepEvery || at.Before(c.kept) {
		c.keep()
	}
	return at
}

// passed is the monotonic time that passed since the last reading, never less than none.
func (c *Clock) passed() time.Duration {
	mono := c.elapsed()
	passed := max(mono-c.mono, 0)
	c.mono = max(mono, c.mono)
	return passed
}

// Vouch takes the issue time of a newer licence Egret signed as a time already passed. When the clock has run more
// than vouchSkew past it while the system clock reads earlier, a wrong future time was read: the clock and its anchor
// come back to the later of the system time and the issue time, and keep that. Otherwise a later issue time moves the
// anchor on, but never past the latest time the clock gave, so the anchor is never ahead of the clock and a licence
// issued ahead of the clock still starts later. A clock set back is never brought back this way, only a newer signed
// licence moves it, and every licence before that one stays ended.
func (c *Clock) Vouch(issued time.Time) {
	issued = issued.UTC()
	at := c.now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if at.Before(c.seen) && c.seen.Sub(issued) > vouchSkew {
		c.seen = later(at, issued)
		c.anchor = c.seen
		c.keep()
		return
	}
	if bound := earlier(issued, c.seen); bound.After(c.anchor) {
		c.anchor = bound
		c.keep()
	}
}

// earlier is the earlier of two times.
func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// later is the later of two times.
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// keep writes the time seen and the anchor in the licence folder, when there is one.
func (c *Clock) keep() {
	if c.dir == "" {
		return
	}
	text := c.seen.Format(time.RFC3339Nano) + "\n" + c.anchor.Format(time.RFC3339Nano)
	if writeIn(c.dir, clockFile, []byte(text)) == nil {
		c.kept = c.seen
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
