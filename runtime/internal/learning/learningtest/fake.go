// Package learningtest holds in-memory fakes of each learning interface, and the one conformance suite every
// LessonStore, CaseStore, Switches and TicketSender passes: these fakes and the run database tables alike.
package learningtest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

type tenantKey struct{ tenant, key string }

type cursorAt struct {
	cursor string
	since  time.Time
}

// Lessons is a LessonStore held in this process.
type Lessons struct {
	mu      sync.Mutex
	lessons map[tenantKey]learning.Lesson
	refused map[tenantKey]learning.Refusal
	numbers map[tenantKey]map[string]learning.Numbers
	cursors map[tenantKey]cursorAt
}

// NewLessons gives an empty lesson store.
func NewLessons() *Lessons {
	return &Lessons{
		lessons: map[tenantKey]learning.Lesson{}, refused: map[tenantKey]learning.Refusal{},
		numbers: map[tenantKey]map[string]learning.Numbers{}, cursors: map[tenantKey]cursorAt{},
	}
}

var _ learning.LessonStore = (*Lessons)(nil)

// IsOpen says whether a state holds a proposal open.
func IsOpen(s learning.State) bool {
	return s == learning.StateProposed || s == learning.StateWaiting || s == learning.StateApproved
}

func (l *Lessons) openTwin(tenant string, lesson learning.Lesson) bool {
	for key, held := range l.lessons {
		if key.tenant == tenant && held.ID != lesson.ID && held.Fingerprint == lesson.Fingerprint && IsOpen(held.State) {
			return true
		}
	}
	return false
}

// Save keeps a lesson by id, refusing a second open lesson of one fingerprint.
func (l *Lessons) Save(_ context.Context, tenant string, lesson learning.Lesson) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if IsOpen(lesson.State) && l.openTwin(tenant, lesson) {
		return fmt.Errorf("%w: fingerprint %s", learning.ErrOpenProposal, lesson.Fingerprint)
	}
	l.lessons[tenantKey{tenant, lesson.ID}] = lesson
	return nil
}

// Lesson gives a lesson by id.
func (l *Lessons) Lesson(_ context.Context, tenant, id string) (learning.Lesson, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	lesson, found := l.lessons[tenantKey{tenant, id}]
	return lesson, found, nil
}

// Open gives an agent's open lessons, oldest first.
func (l *Lessons) Open(_ context.Context, tenant, agent string) ([]learning.Lesson, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	open := []learning.Lesson{}
	for key, lesson := range l.lessons {
		if key.tenant == tenant && lesson.Agent == agent && IsOpen(lesson.State) {
			open = append(open, lesson)
		}
	}
	slices.SortFunc(open, func(a, b learning.Lesson) int { return a.Created.Compare(b.Created) })
	return open, nil
}

// SetState moves a lesson while it is in from.
func (l *Lessons) SetState(_ context.Context, tenant, id string, from, to learning.State) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := tenantKey{tenant, id}
	lesson, found := l.lessons[key]
	if !found || lesson.State != from {
		return false, nil
	}
	lesson.State = to
	if IsOpen(to) && l.openTwin(tenant, lesson) {
		return false, fmt.Errorf("%w: fingerprint %s", learning.ErrOpenProposal, lesson.Fingerprint)
	}
	l.lessons[key] = lesson
	return true, nil
}

// Refused says whether a fingerprint was refused.
func (l *Lessons) Refused(_ context.Context, tenant, fingerprint string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range l.refused {
		if key.tenant == tenant && l.refused[key].Fingerprint == fingerprint {
			return true, nil
		}
	}
	return false, nil
}

// Refuse keeps a refusal.
func (l *Lessons) Refuse(_ context.Context, tenant string, r learning.Refusal) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refused[tenantKey{tenant, r.Fingerprint + "\x00" + r.Lesson}] = r
	return nil
}

// SaveNumbers keeps an agent's weekly row.
func (l *Lessons) SaveNumbers(_ context.Context, tenant string, n learning.Numbers) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := tenantKey{tenant, n.Agent}
	if l.numbers[key] == nil {
		l.numbers[key] = map[string]learning.Numbers{}
	}
	l.numbers[key][n.Week] = n
	return nil
}

// Numbers gives an agent's last weekly rows, newest first.
func (l *Lessons) Numbers(_ context.Context, tenant, agent string, weeks int) ([]learning.Numbers, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rows := []learning.Numbers{}
	for _, n := range l.numbers[tenantKey{tenant, agent}] {
		rows = append(rows, n)
	}
	slices.SortFunc(rows, func(a, b learning.Numbers) int { return compareText(b.Week, a.Week) })
	return rows[:min(len(rows), max(weeks, 0))], nil
}

func compareText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Cursor gives where an agent's last scan stopped.
func (l *Lessons) Cursor(_ context.Context, tenant, agent string) (string, time.Time, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	held := l.cursors[tenantKey{tenant, agent}]
	return held.cursor, held.since, nil
}

// SaveCursor keeps where an agent's scan stopped.
func (l *Lessons) SaveCursor(_ context.Context, tenant, agent, cursor string, since time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cursors[tenantKey{tenant, agent}] = cursorAt{cursor: cursor, since: since}
	return nil
}

// Cases is a CaseStore held in this process.
type Cases struct {
	mu    sync.Mutex
	cases map[tenantKey][]learning.Case
}

// NewCases gives an empty case store.
func NewCases() *Cases {
	return &Cases{cases: map[tenantKey][]learning.Case{}}
}

var _ learning.CaseStore = (*Cases)(nil)

// Keep keeps a case, replacing the case of the same agent, run and sort.
func (c *Cases) Keep(_ context.Context, tenant string, kept learning.Case) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := tenantKey{tenant, kept.Agent + "\x00" + kept.Sort}
	held := slices.DeleteFunc(c.cases[key], func(k learning.Case) bool { return k.Run == kept.Run })
	c.cases[key] = append(held, kept)
	return nil
}

// Cases gives an agent's cases of one sort, newest first.
func (c *Cases) Cases(_ context.Context, tenant, agent, sort string, limit int) ([]learning.Case, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	held := slices.Clone(c.cases[tenantKey{tenant, agent + "\x00" + sort}])
	slices.Reverse(held)
	return held[:min(len(held), max(limit, 0))], nil
}

// Tickets is a TicketSender held in this process, one ticket per lesson.
type Tickets struct {
	mu      sync.Mutex
	tickets map[string]learning.Ticket
	// Connection is the ticket connection the fake names on each ticket.
	Connection string
}

// NewTickets gives a sender with no tickets, naming the connection given.
func NewTickets(connection string) *Tickets {
	return &Tickets{tickets: map[string]learning.Ticket{}, Connection: connection}
}

var _ learning.TicketSender = (*Tickets)(nil)

// Find gives a lesson's ticket.
func (s *Tickets) Find(_ context.Context, lesson string) (learning.Ticket, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, found := s.tickets[lesson]
	return ticket, found, nil
}

// Create opens a lesson's ticket, giving the one already open for it.
func (s *Tickets) Create(_ context.Context, b learning.Brief) (learning.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if held, found := s.tickets[b.Lesson]; found {
		return held, nil
	}
	key := "BAO-" + strconv.Itoa(len(s.tickets)+1)
	ticket := learning.Ticket{
		Lesson: b.Lesson, Connection: s.Connection, Key: key, URL: "https://tickets.example/" + key,
		State: learning.TicketCreated, Attempts: 1,
	}
	s.tickets[b.Lesson] = ticket
	return ticket, nil
}

// Entitlement gives the same grant every time.
type Entitlement struct {
	Grant learning.Grant
}

var _ learning.Entitlement = Entitlement{}

// Momo gives the fake's grant.
func (e Entitlement) Momo(context.Context, time.Time) learning.Grant {
	return e.Grant
}

// Switches is the Momo switches held in this process.
type Switches struct {
	mu       sync.Mutex
	switches map[tenantKey]learning.Switch
}

// NewSwitches gives no switches, so every agent reads off.
func NewSwitches() *Switches {
	return &Switches{switches: map[tenantKey]learning.Switch{}}
}

var _ learning.Switches = (*Switches)(nil)

// Get gives the agent's own switch, else the switch of every agent, else off.
func (s *Switches) Get(_ context.Context, tenant, agent string) (learning.Switch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if own, found := s.switches[tenantKey{tenant, agent}]; found {
		return own, nil
	}
	if every, found := s.switches[tenantKey{tenant, learning.EveryAgent}]; found {
		return every, nil
	}
	return learning.Switch{Agent: agent}, nil
}

// Set keeps a switch.
func (s *Switches) Set(_ context.Context, tenant string, sw learning.Switch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.switches[tenantKey{tenant, sw.Agent}] = sw
	return nil
}
