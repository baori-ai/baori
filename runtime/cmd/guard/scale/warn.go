package scale

import (
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// OutsideReads is the warning of each loop whose items do not come from a connector read tool: a list made by a code
// step, given in the run input or held anywhere else in the context is read outside the connectors, so the guard
// cannot slice its reading. It never fails the scale test.
func OutsideReads(steps []plan.Step, loops []Loop) []string {
	warnings := []string{}
	for _, l := range loops {
		if l.Step == nil || l.Step.Tool != "" {
			continue
		}
		if from, ok := listSource(steps, l.Step.Reads); ok {
			warnings = append(warnings, "loop "+l.Path+" takes its items from "+from+
				", not from a connector read tool, which cannot be sliced")
		}
	}
	return warnings
}

// listSource says where a loop's list comes from, and false when it is the output of a connector read tool.
func listSource(steps []plan.Step, reads []string) (string, bool) {
	if len(reads) == 0 {
		return "no list it names", true
	}
	read := reads[0]
	first, _, _ := strings.Cut(read, ".")
	if first == "input" {
		return "the run input " + read, true
	}
	from := stepNamed(steps, first)
	switch {
	case from == nil:
		return "the context value " + read, true
	case from.Kind == plan.KindTool && from.Access != plan.AccessWrite:
		return "", false
	default:
		return from.Kind + " step " + first + " (" + read + ")", true
	}
}

// stepNamed finds the step of an id anywhere in the steps, or nil.
func stepNamed(steps []plan.Step, id string) *plan.Step {
	for i := range steps {
		if steps[i].ID == id {
			return &steps[i]
		}
		if found := stepNamed(steps[i].Steps, id); found != nil {
			return found
		}
	}
	return nil
}

// NearCeiling is the warning of each step that ran near its ceiling, as work that cannot be sliced does. It never
// fails the scale test.
func NearCeiling(lives ...Life) []string {
	seen := map[string]bool{}
	warnings := []string{}
	for _, life := range lives {
		for _, event := range life.Events {
			if event.Name != events.NameWorkNearCeiling {
				continue
			}
			path := stepPathOf(event.Value["step"])
			if !seen[path] {
				seen[path] = true
				warnings = append(warnings, "step "+path+" ran near its ceiling, which cannot be sliced")
			}
		}
	}
	return warnings
}

// EarlyAnswers gives each slow step's ticket its answer as soon as the ticket is made, before the step has parked,
// and then once more.
type EarlyAnswers struct {
	Tickets  map[string]any
	Answer   func(tickets.Ref, any) (bool, error)
	mu       sync.Mutex
	pending  sync.WaitGroup
	answered []TicketAnswer
}

// Mint answers the ticket of ref twice, when the scale file gives an answer for its step.
func (a *EarlyAnswers) Mint(ref tickets.Ref) {
	payload, ok := a.Tickets[ref.Path]
	if !ok {
		payload, ok = a.Tickets[lastSegment(ref.Path)]
	}
	if !ok {
		return
	}
	a.pending.Go(func() {
		for range 2 {
			applied, _ := a.Answer(ref, payload)
			a.mu.Lock()
			a.answered = append(a.answered, TicketAnswer{Path: ref.Path, Applied: applied})
			a.mu.Unlock()
		}
	})
}

// Wait waits until every answer has been given.
func (a *EarlyAnswers) Wait() { a.pending.Wait() }

// Given is every answer given so far.
func (a *EarlyAnswers) Given() []TicketAnswer {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.answered
}

// MintTold tells the scale mode each ticket made, after the guard's minter made it.
type MintTold struct {
	slowtool.Minter
	Told func(tickets.Ref)
}

// Mint makes the ticket's address, then tells it.
func (m MintTold) Mint(ref tickets.Ref) string {
	address := m.Minter.Mint(ref)
	m.Told(ref)
	return address
}

// lastSegment is a step path's own id: the last part after the loop and item parts.
func lastSegment(path string) string {
	return path[strings.LastIndex(path, "/")+1:]
}
