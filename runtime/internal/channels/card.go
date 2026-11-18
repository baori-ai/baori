package channels

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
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

// Addressee is one row of who a write addresses, as the guard laid it over the approval's shown values: its label,
// From, To, Cc, Bcc, Reply-To or Invitees, the names it holds, and the words a card shows for it.
type Addressee struct {
	Label string
	Names []string
	Text  string
}

// InConsole is the line a chat card shows when its addressee rows would pass the channel's message limit.
const InConsole = "Too many to list here: the run page in the console lists everyone this sends to."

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
	Addressees []Addressee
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

// CardHandedOver is the state of a card that tells one person a gate handed its run to their team: words and the run
// page link, with nothing to answer.
const CardHandedOver = "handedOver"

// Compose builds the card of a note: open while the approval waits, answered, or expired.
func Compose(note engine.ChannelNote, console string) Card {
	approval := note.Approval
	card := Card{
		ApprovalID: approval.ID, Revision: approval.Revision, Agent: note.Agent, RunID: approval.RunID,
		Title: note.Title, Addressees: addresseesOf(approval), Values: valuesOf(approval), Risk: note.Risk,
		Approvers: slices.Clone(approval.Approvers),
		Count:     max(approval.Count, 1), Deadline: approval.ExpiresAt, State: stateOf(approval),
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

// HighRiskLine is what a chat card of a high-risk approval says in place of buttons, before its link to the console.
const HighRiskLine = "A high-risk approval must be answered in the console after you sign in again."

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

// addresseesOf gives the addressee rows of an approval, in the order the guard laid them.
func addresseesOf(approval store.Approval) []Addressee {
	listed, _ := approval.Shows[connections.AddresseesKey].([]any)
	rows := make([]Addressee, 0, len(listed))
	for _, raw := range listed {
		one, _ := raw.(map[string]any)
		row := Addressee{Names: []string{}}
		row.Label, _ = one["label"].(string)
		row.Text, _ = one["text"].(string)
		names, _ := one["names"].([]any)
		for _, name := range names {
			row.Names = append(row.Names, fmt.Sprint(name))
		}
		rows = append(rows, row)
	}
	return rows
}

// AddresseeRows gives the rows a chat card shows within the channel's limit on their words: every row as it is, or,
// when they would pass it, the count of names of each row that holds more than one, with true so the card adds
// InConsole. Each row is measured as the channel writes it, its line after escaping and a separator of two, so a row
// escaping makes longer is counted before the channel's own cap. A row is never left out.
func (c Card) AddresseeRows(limit int, line func(Addressee) string) ([]Addressee, bool) {
	size := 0
	for _, row := range c.Addressees {
		size += len(line(row)) + 2
	}
	if size <= limit {
		return c.Addressees, false
	}
	counted := make([]Addressee, 0, len(c.Addressees))
	for _, row := range c.Addressees {
		if len(row.Names) > 1 {
			row.Text = fmt.Sprintf("%d addresses", len(row.Names))
		}
		counted = append(counted, row)
	}
	return counted, true
}
