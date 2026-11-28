// Package wakes is the seam that turns the guard's timers into wakes an outside scheduler delivers: the wake, the
// Scheduler a driver implements, the names a wake is armed under, the one-time wakes of an approval and a parked run,
// the daily sweep, and what the guard does for one wake. It holds no driver: the EventBridge one is in eventbridge.
package wakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The kinds of wake: a sweep settles every approval and parked run from the store; a route starts one schedule or
// sync route at its time.
const (
	KindSweep = "sweep"
	KindRoute = "route"
)

// NameLimit is the longest name a wake is armed under.
const NameLimit = 64

// RoutePrefix starts the name of every route wake, and no other.
const RoutePrefix = "route-"

// DailyName is the name of the daily sweep wake.
const DailyName = "sweep-daily"

const (
	hashSize    = 24
	dailyHour   = 3
	remindPart  = "remind"
	againPart   = "remind-again"
	escalate    = "escalate"
	expirePart  = "expire"
	parkPart    = "park"
	ticketPart  = "deadline"
	checkPart   = "checkback"
	goOnPart    = "continue"
	routeKeySep = "\x00"
)

var errWake = errors.New("the wake is refused")

// Wake is one thing an outside scheduler wakes the guard for: its kind, the name it is armed under, and its time.
type Wake struct {
	Kind string
	Name string
	At   time.Time
	// Step names the one step attempt a check-back wake reminds, so the guard reads that step alone; nil for others.
	Step *StepKey
}

// StepKey is one attempt of one step of a run, the key a reminder reads its step by.
type StepKey struct {
	Run     string `json:"run"`
	Path    string `json:"path"`
	Attempt int    `json:"attempt"`
}

// Scheduler is the driver seam that arms wakes outside the guard: a one-time wake, a repeating wake on a cadence,
// and the cancel of a wake by its name.
type Scheduler interface {
	Once(ctx context.Context, wake Wake) error
	Repeat(ctx context.Context, wake Wake, cadence entries.Schedule) error
	Cancel(ctx context.Context, wake Wake) error
}

// Inside is the scheduler of a guard whose own loops keep the time: it arms nothing.
type Inside struct{}

// Once arms nothing.
func (Inside) Once(context.Context, Wake) error { return nil }

// Repeat arms nothing.
func (Inside) Repeat(context.Context, Wake, entries.Schedule) error { return nil }

// Cancel cancels nothing.
func (Inside) Cancel(context.Context, Wake) error { return nil }

// Refusal is a driver's answer that armed nothing: the status and the error code the scheduler gave.
type Refusal struct {
	Status int
	Code   string
	Action string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("%s answered %d %s", r.Action, r.Status, r.Code)
}

// fitting is what a wake name may hold.
func fitting(name string) bool {
	return len(name) > 0 && len(name) <= NameLimit && nameShape.MatchString(name)
}

// nameShape holds the characters an outside scheduler takes in a name.
var nameShape = regexp.MustCompile(`^[0-9A-Za-z._-]+$`)

func hashed(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:hashSize]
}

// nameOf joins its parts with hyphens, or hashes them behind the first part's kind when the result does not fit.
func nameOf(kind string, parts ...string) string {
	name := strings.Join(append([]string{kind}, parts...), "-")
	if fitting(name) {
		return name
	}
	return kind + "-" + hashed(strings.Join(parts, routeKeySep))
}

// RouteName is the name a route's wake is armed under: the prefix and a hash of the route's kind, set, agent and
// address, so every route gets its own name whatever its length, and a changed cadence keeps it.
func RouteName(route entries.Route) string {
	return RoutePrefix + hashed(strings.Join([]string{route.Kind, route.Set, route.Agent, route.Address}, routeKeySep))
}

// ForApproval gives a one-time sweep wake for each of an approval's reminders, escalation and deadline it has.
func ForApproval(approval store.Approval) []Wake {
	timed := []struct {
		part string
		at   time.Time
	}{
		{remindPart, approval.RemindAt},
		{againPart, approval.RemindAgainAt},
		{escalate, approval.EscalateAt},
		{expirePart, approval.ExpiresAt},
	}
	found := []Wake{}
	for _, one := range timed {
		if !one.at.IsZero() {
			found = append(found, Wake{Kind: KindSweep, Name: nameOf(one.part, approval.ID), At: one.at.UTC()})
		}
	}
	return found
}

// ForPark is the one-time sweep wake of a run parked at its budget, at the end of the park setting's wait.
func ForPark(runID string, at time.Time) Wake {
	return Wake{Kind: KindSweep, Name: nameOf(parkPart, runID), At: at.UTC()}
}

// ForTicket is the one-time sweep wake at the deadline of one attempt of a slow step's ticket.
func ForTicket(runID, path string, attempt int, at time.Time) Wake {
	return Wake{Kind: KindSweep, Name: nameOf(ticketPart, runID, path, strconv.Itoa(attempt)), At: at.UTC()}
}

// ForContinue is the one-time sweep wake that starts the next invocation of a run whose invocation ran low: the run
// is saved running with its lease free, and the next invocation resumes it from its record (split rule 3).
func ForContinue(runID string, at time.Time) Wake {
	return Wake{Kind: KindSweep, Name: nameOf(goOnPart, runID, strconv.FormatInt(at.Unix(), 10)), At: at.UTC()}
}

// ForCheckBack is the one-time sweep wake of the next check-back reminder of one attempt of a slow step. It is deleted
// once it fired, and the reminder that finds nothing arms the next.
func ForCheckBack(runID, path string, attempt int, at time.Time) Wake {
	return Wake{
		Kind: KindSweep, Name: nameOf(checkPart, runID, path, strconv.Itoa(attempt)), At: at.UTC(),
		Step: &StepKey{Run: runID, Path: path, Attempt: attempt},
	}
}

// DeliverPrefix starts the name of every delivery wake, and no other.
const DeliverPrefix = "deliver-"

// DeliveryWake is the one-time sweep wake of one attempt to deliver a run's outcome, named deliver-<run>-<attempt>
// in full, never hashed, so DeliveryOf reads the run and the attempt back from the name alone.
func DeliveryWake(runID string, attempt int, at time.Time) Wake {
	return Wake{Kind: KindSweep, Name: DeliverPrefix + runID + "-" + strconv.Itoa(attempt), At: at.UTC()}
}

// DeliveryOf reads the run id and the attempt from a delivery wake's name; false when the name is not one, or its
// attempt is not a whole number from 1.
func DeliveryOf(name string) (string, int, bool) {
	rest, found := strings.CutPrefix(name, DeliverPrefix)
	cut := strings.LastIndex(rest, "-")
	if !found || cut <= 0 {
		return "", 0, false
	}
	attempt, err := strconv.Atoi(rest[cut+1:])
	if err != nil || attempt < 1 || rest[cut+1] == '+' {
		return "", 0, false
	}
	return rest[:cut], attempt, true
}

// Daily is the daily sweep wake, the backstop of every one-time wake that was not armed, and its cadence.
func Daily() (Wake, entries.Schedule) {
	hour, minute := dailyHour, 0
	return Wake{Kind: KindSweep, Name: DailyName}, entries.Schedule{
		Cadence: "daily", Hour: &hour, Minute: &minute, Zone: "UTC",
	}
}

// Payload is a wake as an outside scheduler's target input carries it.
type Payload struct {
	Kind string   `json:"kind"`
	Name string   `json:"name"`
	At   string   `json:"at"`
	Step *StepKey `json:"step,omitempty"`
}

// Parse reads a wake an outside scheduler delivered, and refuses one that is not JSON, has another kind, a name that
// does not fit or a time that is not an RFC 3339 UTC instant.
func Parse(data []byte) (Wake, error) {
	var payload Payload
	if err := json.Unmarshal(data, &payload); err != nil {
		return Wake{}, fmt.Errorf("%w: it is not a JSON wake: %w", errWake, err)
	}
	if payload.Kind != KindSweep && payload.Kind != KindRoute {
		return Wake{}, fmt.Errorf("%w: its kind is sweep or route, found %q", errWake, payload.Kind)
	}
	if !fitting(payload.Name) {
		return Wake{}, fmt.Errorf("%w: its name is 1 to %d characters of 0-9, a-z, A-Z, '-', '_' and '.'", errWake,
			NameLimit)
	}
	at, err := time.Parse(time.RFC3339, payload.At)
	if _, offset := at.Zone(); err != nil || offset != 0 {
		return Wake{}, fmt.Errorf("%w: its time is an RFC 3339 UTC instant, found %q", errWake, payload.At)
	}
	if !whole(payload.Step) {
		return Wake{}, fmt.Errorf("%w: its step names a run, a path and an attempt from 1", errWake)
	}
	return Wake{Kind: payload.Kind, Name: payload.Name, At: at.UTC(), Step: payload.Step}, nil
}

// whole tells whether a wake's step key, when it has one, names a run, a path and an attempt from 1.
func whole(step *StepKey) bool {
	return step == nil || (step.Run != "" && step.Path != "" && step.Attempt >= 1)
}
