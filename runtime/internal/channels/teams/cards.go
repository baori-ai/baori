// Package teams is the Microsoft Teams channel driver: an Adaptive Card for every card state, the change form as a
// dialog, the invoke activity of a press, the live client and the fake. It renders and parses only; the card is
// composed in channels, as for Slack.
package teams

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type block = map[string]any

// The keys and names an Adaptive Card and an invoke use more than once.
const (
	keyType     = "type"
	keyText     = "text"
	keyData     = "data"
	keyValue    = "value"
	keyTitle    = "title"
	keyMeta     = "baori"
	keyVerb     = "verb"
	cardType    = "application/vnd.microsoft.card.adaptive"
	submitKind  = "Action.Submit"
	executeKind = "Action.Execute"
	textBlock   = "TextBlock"
	keyTeams    = "msteams"
	keyTask     = "task"
	kindMessage = "message"
)

// metaOf is what a button and the change form carry: the approval and the revision of the values shown, nothing else.
func metaOf(card channels.Card) string {
	return card.ApprovalID + ":" + strconv.Itoa(card.Revision)
}

func line(words string) block {
	return block{keyType: textBlock, keyText: words, "wrap": true}
}

func adaptive(body, actions []any) block {
	return block{
		keyType: "AdaptiveCard", "$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "version": "1.5",
		"body": body, "actions": actions,
	}
}

func attachment(card block) block {
	return block{"contentType": cardType, "content": card}
}

// Card lays a card out as Slack's blocks do: what will change, who it addresses, the values, the risk, who may answer
// and by when, then its buttons, its answer, or why it closed, and the run page link last.
func Card(card channels.Card) map[string]any {
	body := []any{
		block{keyType: textBlock, keyText: escape(card.Title), "wrap": true, "weight": "Bolder"},
		line(fmt.Sprintf("Agent %s, run %s", escape(card.Agent), escape(card.RunID))),
	}
	if card.State == channels.CardHandedOver {
		return adaptive(append(body, line("[Open the run page]("+card.RunLink+") for the details.")), []any{})
	}
	body = append(body, addresseeLines(card)...)
	if values := valueLines(card); values != "" {
		body = append(body, line(values))
	}
	body = append(body, line(facts(card)))
	if progress := card.Progress(); progress != "" {
		body = append(body, line(progress))
	}
	said, actions := outcome(card)
	if said != "" {
		body = append(body, line(said))
	}
	body = append(body, line("[Open the run page]("+card.RunLink+") for the details."))
	return adaptive(body, actions)
}

// addresseeLimit is the most characters the addressee rows take, kept well inside the size Teams takes for one
// message.
const addresseeLimit = 3000

// addresseeLines lays out who the write addresses, above every other value, in one text block never folded away.
func addresseeLines(card channels.Card) []any {
	rows, counted := card.AddresseeRows(addresseeLimit, addresseeLine)
	if len(rows) == 0 {
		return nil
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, addresseeLine(row))
	}
	body := []any{line(strings.Join(lines, "\n\n"))}
	if counted {
		body = append(body, line(channels.InConsole+" [Open the run page]("+card.RunLink+")."))
	}
	return body
}

func valueLines(card channels.Card) string {
	lines := make([]string, 0, len(card.Values))
	for _, value := range card.Values {
		if value.Changed {
			lines = append(lines, fmt.Sprintf("**%s**: proposed %v, approved %v", label(value.Name), value.Proposed,
				value.Approved))
			continue
		}
		lines = append(lines, fmt.Sprintf("**%s**: %v", label(value.Name), value.Proposed))
	}
	return strings.Join(lines, "\n\n")
}

func facts(card channels.Card) string {
	lines := []string{"**Risk**: " + orWord(card.Risk, "not stated"), "**Who may answer**: " +
		strings.Join(card.Approvers, ", ")}
	if !card.Deadline.IsZero() {
		lines = append(lines, "**Answer by**: "+when(card.Deadline))
	}
	return strings.Join(lines, "\n\n")
}

// when is a time each reader sees in their own zone and format.
func when(at time.Time) string {
	stamp := at.UTC().Format("2006-01-02T15:04:05Z")
	return fmt.Sprintf("{{DATE(%s, SHORT)}} at {{TIME(%s)}}", stamp, stamp)
}

func outcome(card channels.Card) (string, []any) {
	switch {
	case card.State == store.CardExpired:
		return "The time to answer ran out, so nothing was sent.", []any{}
	case card.State == store.CardVoided:
		return "Replaced: a value changed, so this card was replaced. Answer on the new card below.", []any{}
	case card.State == store.CardAnswered:
		return answeredLine(card), []any{}
	case card.HighRisk():
		return channels.HighRiskLine + " [Sign in and answer it in the console](" + card.RunLink + ").", []any{}
	default:
		return "", buttons(card)
	}
}

func answeredLine(card channels.Card) string {
	if len(card.Answers) == 0 {
		return decisionWord(card.Decision)
	}
	last := card.Answers[len(card.Answers)-1]
	return fmt.Sprintf("%s by %s through %s, %s", decisionWord(card.Decision), last.By, last.Via, when(last.At))
}

func decisionWord(decision string) string {
	if decision == store.ApprovalDeclined {
		return "Refused"
	}
	return "Approved"
}

func buttons(card channels.Card) []any {
	actions := []any{}
	for _, name := range card.Buttons() {
		switch name {
		case channels.PressApprove:
			actions = append(actions, execute(card, name, "Approve", "positive"))
		case channels.PressRefuse:
			actions = append(actions, execute(card, name, "Refuse", "destructive"))
		default:
			actions = append(actions, changeButton(card))
		}
	}
	return actions
}

func execute(card channels.Card, verb, title, style string) block {
	return block{
		keyType: executeKind, keyVerb: verb, keyTitle: title, "style": style, keyData: block{keyMeta: metaOf(card)},
	}
}

// changeButton opens the change form as a dialog, which Teams asks the bot for with a task/fetch invoke.
func changeButton(card channels.Card) block {
	return block{keyType: submitKind, keyTitle: "Change", keyData: block{
		keyTeams: block{keyType: "task/fetch"}, keyVerb: channels.PressChange, keyMeta: metaOf(card),
	}}
}

func label(name string) string {
	if name == "" {
		return "Value"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func orWord(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

// escape keeps a value from being read as card markdown.
// addresseeLine is one addressee row as the text block shows it, escaped.
func addresseeLine(row channels.Addressee) string {
	return fmt.Sprintf("**%s**: %s", row.Label, escape(row.Text))
}

func escape(value string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "[", `\[`, "]", `\]`).Replace(value)
}
