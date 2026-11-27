package testenv

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

const stateFile = "state.json"

// Outcome is what a message is given.
type Outcome string

// The outcomes of a message.
const (
	OutcomeDelivered Outcome = "delivered"
	OutcomeHeld      Outcome = "held"
)

// Decision is what the environment did with one message.
type Decision struct {
	Outcome Outcome
	// Reason is why it was held: ReasonOutsideReach or ReasonFirstContact. Empty when it was delivered.
	Reason string
	// HeldID names the kept message when it was held.
	HeldID string
}

// Admission is the answer to one run asking to start.
type Admission struct {
	Allowed bool
	// Warning is set from 80 percent of the ceiling until the ceiling is reached.
	Warning bool
	State   string
	Runs    int
	Ceiling int
	// ResumesAt is the next midnight, set while the environment is paused.
	ResumesAt time.Time
}

// ErrPaused is the refusal of a run past the day's ceiling.
var ErrPaused = errors.New("this test environment has reached its runs for today and runs again at midnight")

// Options is what a Guard reads. Clock, View, Store and Counts are injected: no rule here reads the wall clock.
type Options struct {
	Environment string
	Clock       func() time.Time
	// View is the reach of the environment from the verified policy feed. False when the feed is closed (missing,
	// unreadable, unsigned or older): no named person, no listed domain and no system is reached.
	View func() (View, bool)
	// Member says whether an address is a signed-in company member of the environment.
	Member func(address string) bool
	Store  *Store
	// Counts is told the counts after every change, for the counts file. Nil writes none.
	Counts func(policyfeed.EnvCounts) error
	Logger *slog.Logger
}

type state struct {
	Day     string   `json:"day"`
	Runs    int      `json:"runs"`
	Checked []string `json:"checked"`
}

// Guard enforces the reach, the held messages, the run ceiling and the first-contact hold of one environment.
type Guard struct {
	options Options
	mu      sync.Mutex
	state   state
}

// New returns the guard over its options, reading the state a restart must keep: the day's runs and the connections a
// person has checked.
func New(options Options) (*Guard, error) {
	if options.Clock == nil || options.View == nil || options.Store == nil || options.Environment == "" {
		return nil, errors.New("testenv: a guard needs its environment, a clock, a view and a store")
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	g := &Guard{options: options}
	raw, err := os.ReadFile(g.path())
	if err == nil {
		_ = json.Unmarshal(raw, &g.state)
	}
	return g, nil
}

func (g *Guard) path() string { return filepath.Join(g.options.Store.dir, stateFile) }

func (g *Guard) save() {
	raw, _ := json.Marshal(g.state)
	temporary := g.path() + ".tmp"
	if os.WriteFile(temporary, raw, fileMode) == nil {
		_ = os.Rename(temporary, g.path())
	}
}

// roll starts a new day when midnight has passed.
func (g *Guard) roll(now time.Time) {
	if today := day(now); g.state.Day != today {
		g.state.Day, g.state.Runs = today, 0
	}
}

// Deliver decides one message of a connection to recipients. Inside the reach it is delivered, unless it is the first
// of a connection no person has checked yet, which is held. Anything else is held, encrypted. message is kept as given
// and is what a person later sends to themselves.
func (g *Guard) Deliver(connection string, recipients []string, message json.RawMessage) (Decision, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	view, _ := g.options.View()
	reason := ReasonOutsideReach
	if g.inside(view, recipients) {
		if slices.Contains(g.state.Checked, g.options.Store.ConnectionID(connection)) {
			return Decision{Outcome: OutcomeDelivered}, nil
		}
		reason = ReasonFirstContact
	}
	id, err := g.options.Store.Put(Held{
		Connection: g.options.Store.ConnectionID(connection), Recipients: recipients, Reason: reason, Message: message,
	})
	if err != nil {
		return Decision{}, err
	}
	g.publish()
	return Decision{Outcome: OutcomeHeld, Reason: reason, HeldID: id}, nil
}

func (g *Guard) inside(view View, recipients []string) bool {
	if len(recipients) == 0 {
		return false
	}
	return !slices.ContainsFunc(recipients, func(address string) bool {
		return !view.reaches(address, g.options.Member)
	})
}

// System says whether the environment may call a system and whether its logs stay metadata only. A closed feed lists
// no system.
func (g *Guard) System(host string) (System, bool) {
	view, _ := g.options.View()
	return view.System(host)
}

// SendToMe delivers a held message to one person instead of its recipients, only when that person is inside the
// reach, and then deletes it. Sending one message that was held as a first contact is the check: its connection is
// delivered from then on, inside the reach.
func (g *Guard) SendToMe(id, person string, deliver func(recipient string, message json.RawMessage) error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	held, err := g.options.Store.Get(id)
	if err != nil {
		return err
	}
	view, _ := g.options.View()
	if !view.reaches(person, g.options.Member) {
		return ErrNotHeld
	}
	if err := deliver(person, held.Message); err != nil {
		return err
	}
	if held.Reason == ReasonFirstContact && !slices.Contains(g.state.Checked, held.Connection) {
		g.state.Checked = append(g.state.Checked, held.Connection)
		g.save()
	}
	if err := g.options.Store.Delete(id); err != nil {
		return err
	}
	g.publish()
	return nil
}

// Held lists what is held, with no recipient and no body, oldest first: what a person picks one to send from.
func (g *Guard) Held() []HeldInfo { return g.options.Store.List() }

// Reference is the opaque name the step that sent a held message is told, which never releases it.
func (g *Guard) Reference(id string) string { return g.options.Store.Reference(id) }

// Admit asks to start one run. Under the ceiling it is allowed and counted; the run that reaches 80 percent warns, and
// the run that reaches the ceiling is the last of the day: the next is refused until midnight.
func (g *Guard) Admit() Admission {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.options.Clock()
	g.roll(now)
	ceiling := g.ceiling()
	if g.state.Runs >= ceiling {
		return Admission{
			State: StatePaused, Runs: g.state.Runs, Ceiling: ceiling, ResumesAt: midnightAfter(now),
		}
	}
	g.state.Runs++
	g.save()
	state := stateOf(g.state.Runs, ceiling)
	if state != StateOK && (g.state.Runs-1)*100 < ceiling*warnAtPercent {
		g.options.Logger.Warn("this test environment has used 80 percent of its runs for today",
			slog.Int("runs", g.state.Runs), slog.Int("ceiling", ceiling))
	}
	g.publish()
	return Admission{
		Allowed: true, Warning: state == StateWarning, State: state, Runs: g.state.Runs, Ceiling: ceiling,
	}
}

func (g *Guard) ceiling() int {
	if view, ok := g.options.View(); ok && view.MaxRuns > 0 {
		return min(view.MaxRuns, MaxRunsPerDay)
	}
	return MaxRunsPerDay
}

// Purge deletes the held messages that are seven days old and tells the counts.
func (g *Guard) Purge() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	removed := g.options.Store.Purge()
	g.publish()
	return removed
}

// Counts are the counts of the environment now: held today, runs today, the ceiling and its state, and the first
// messages held per connection by opaque id. Never a name or an address.
func (g *Guard) Counts() policyfeed.EnvCounts {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.counts()
}

func (g *Guard) counts() policyfeed.EnvCounts {
	now := g.options.Clock()
	g.roll(now)
	counts := policyfeed.EnvCounts{
		Ceiling: g.ceiling(), RunsToday: g.state.Runs, FirstContact: map[string]int{},
	}
	counts.State = stateOf(counts.RunsToday, counts.Ceiling)
	for _, held := range g.options.Store.Days() {
		if held.Day == day(now) {
			counts.HeldToday = held.Count
		}
	}
	for _, info := range g.options.Store.List() {
		if info.Reason == ReasonFirstContact {
			counts.FirstContact[info.Connection]++
		}
	}
	return counts
}

// publish hands the counts to the counts file. A file that cannot be written is logged, never a reason to refuse.
func (g *Guard) publish() {
	if g.options.Counts == nil {
		return
	}
	if err := g.options.Counts(g.counts()); err != nil {
		g.options.Logger.Warn("the counts file was not written", slog.Any("error", err))
	}
}
