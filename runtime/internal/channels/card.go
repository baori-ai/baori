package channels

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The risk a card shows no buttons for: such an approval is answered on the console run page only.
const riskHigh = "high"

// Value is one value a card shows: a field a person may change, as proposed and, once approved with a change, as
// approved.
type Value struct {
	Name     string
	Proposed any
	Approved any
	Changed  bool
}

// Answered is one answer a card shows: by whom, the decision, through which channel and when.
type Answered struct {
	By       string
	Decision string
	Via      string
	At       time.Time
}

// Card is an approval card as every channel shows it, composed by the runtime from the engine's note. It shows only the
// values a person may change, never the run's other data, so every member of a channel may read it: the details are
// behind the run page link.
type Card struct {
	ApprovalID string
	Revision   int
	Agent      string
	RunID      string
	Title      string
	Values     []Value
	Risk       string
	Approvers  []string
	Count      int
	Answers    []Answered
	Deadline   time.Time
	State      string
	Decision   string
	RunLink    string
	ReplacedBy string
}

// Compose builds the card of a note: open while the approval waits, answered, or expired.
func Compose(note engine.ChannelNote, console string) Card {
	approval := note.Approval
	card := Card{
		ApprovalID: approval.ID, Revision: approval.Revision, Agent: note.Agent, RunID: approval.RunID,
		Title: note.Title, Values: valuesOf(approval), Risk: note.Risk, Approvers: slices.Clone(approval.Approvers),
		Count: max(approval.Count, 1), Deadline: approval.ExpiresAt, State: stateOf(approval),
		RunLink: strings.TrimRight(console, "/") + "/?run=" + approval.RunID,
	}
	for _, answer := range approval.Answers {
		card.Answers = append(card.Answers, Answered{
			By: answer.By, Decision: answer.Decision, Via: viaOf(answer),
			At: answer.At,
		})
	}
	if approval.Status == store.ApprovalApproved || approval.Status == store.ApprovalDeclined {
		card.Decision = approval.Status
	}
	return card
}

func viaOf(answer store.Answer) string {
	if answer.Via == "" {
		return "console"
	}
	return answer.Via
}

func stateOf(approval store.Approval) string {
	switch approval.Status {
	case store.ApprovalPending:
		return store.CardOpen
	case store.ApprovalExpired:
		return store.CardExpired
	default:
		return store.CardAnswered
	}
}

// valuesOf gives the fields a person may change, as proposed and as agreed so far.
func valuesOf(approval store.Approval) []Value {
	values := make([]Value, 0, len(approval.CanChange))
	for _, name := range approval.CanChange {
		proposed, found := approval.Proposed[name]
		if !found {
			proposed = approval.Shows[name]
		}
		value := Value{Name: name, Proposed: proposed, Approved: proposed}
		if agreed, changed := approval.Agreed[name]; changed {
			value.Approved, value.Changed = agreed, !same(agreed, proposed)
		}
		values = append(values, value)
	}
	return values
}

func same(left, right any) bool {
	a, leftNumber := number(left)
	b, rightNumber := number(right)
	if leftNumber && rightNumber {
		return a == b
	}
	return reflect.DeepEqual(left, right)
}

func number(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	default:
		return 0, false
	}
}

// Buttons are the buttons an open card carries: approve and refuse on a low or medium risk card, and change when the
// approval has fields a person may change. A high-risk, answered, expired or voided card carries none.
func (c Card) Buttons() []string {
	if c.State != store.CardOpen || c.Risk == riskHigh {
		return nil
	}
	if len(c.Values) == 0 {
		return []string{PressApprove, PressRefuse}
	}
	return []string{PressApprove, PressRefuse, PressChange}
}

// HighRisk says the card is answered on the console run page only.
func (c Card) HighRisk() bool {
	return c.Risk == riskHigh
}

// Voided gives the card marked replaced by the card posted after a material edit.
func (c Card) Voided(replacedBy string) Card {
	voided := c
	voided.State, voided.ReplacedBy = store.CardVoided, replacedBy
	return voided
}

// Progress is the line an open card of more than one approver shows: how many of how many approved, and by whom.
// Any other card shows none.
func (c Card) Progress() string {
	if c.Count < 2 || c.State != store.CardOpen {
		return ""
	}
	names := make([]string, 0, len(c.Answers))
	for _, answer := range c.Answers {
		names = append(names, answer.By)
	}
	line := fmt.Sprintf("%d of %d approved", len(c.Answers), c.Count)
	if len(names) > 0 {
		line += ", by " + strings.Join(names, ", ")
	}
	return line
}
