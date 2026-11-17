// Package slack is the Slack channel driver: Block Kit for every card state, the change modal, the interactivity
// payload of a press, the live client and the fake. It renders and parses only; the card is composed in channels.
package slack

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type block = map[string]any

// The keys and the payload type Block Kit and the interactivity payload use more than once.
const (
	keyAction  = "action_id"
	keyBlocks  = "blocks"
	keyText    = "text"
	keyType    = "type"
	viewClosed = "view_closed"
	keyChannel = "channel"
	keyValue   = "value"
)

// valueOf is what a button carries: the approval and the revision of the values it shows, and nothing else.
func valueOf(card channels.Card) string {
	return card.ApprovalID + ":" + strconv.Itoa(card.Revision)
}

func text(kind, words string) block {
	return block{keyType: kind, keyText: words}
}

func section(words string) block {
	return block{keyType: "section", keyText: text("mrkdwn", words)}
}

func contextBlock(words string) block {
	return block{keyType: "context", "elements": []any{text("mrkdwn", words)}}
}

// Message is the chat.postMessage body of a card, its fallback text first.
func Message(channel string, card channels.Card) map[string]any {
	return block{keyChannel: channel, keyText: fallback(card), keyBlocks: Blocks(card)}
}

func fallback(card channels.Card) string {
	if card.State == channels.CardHandedOver {
		return card.Title
	}
	return "Approval needed: " + card.Title
}

// Blocks lays a card out: what will change, who it addresses, the values, the risk, who may answer and by when, then
// its buttons, its answer, or why it closed, and the run page link last.
func Blocks(card channels.Card) []any {
	blocks := []any{
		section("*" + escape(card.Title) + "*"),
		contextBlock(fmt.Sprintf("Agent %s, run %s", escape(card.Agent), escape(card.RunID))),
	}
	if card.State == channels.CardHandedOver {
		return append(blocks, contextBlock("<"+card.RunLink+"|Open the run page> for the details."))
	}
	blocks = append(blocks, addresseeBlocks(card)...)
	if values := valueLines(card); values != "" {
		blocks = append(blocks, section(values))
	}
	blocks = append(blocks, section(facts(card)))
	if progress := card.Progress(); progress != "" {
		blocks = append(blocks, contextBlock(progress))
	}
	blocks = append(blocks, outcome(card)...)
	return append(blocks, contextBlock("<"+card.RunLink+"|Open the run page> for the details."))
}

// addresseeLimit is the most characters the addressee rows take in their one section, whose text Slack caps at 3000.
const addresseeLimit = 3000

// addresseeBlocks lays out who the write addresses, above every other value, as one section never folded away.
func addresseeBlocks(card channels.Card) []any {
	rows, counted := card.AddresseeRows(addresseeLimit, addresseeLine)
	if len(rows) == 0 {
		return nil
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, addresseeLine(row))
	}
	blocks := []any{section(strings.Join(lines, "\n"))}
	if counted {
		blocks = append(blocks, contextBlock(channels.InConsole+" <"+card.RunLink+"|Open the run page>."))
	}
	return blocks
}

// addresseeLine is one addressee row as the section shows it, escaped.
func addresseeLine(row channels.Addressee) string {
	return fmt.Sprintf("*%s*: %s", row.Label, escape(row.Text))
}

func valueLines(card channels.Card) string {
	lines := make([]string, 0, len(card.Values))
	for _, value := range card.Values {
		if value.Changed {
			lines = append(lines, fmt.Sprintf("*%s*: proposed %v, approved %v", label(value.Name), value.Proposed,
				value.Approved))
			continue
		}
		lines = append(lines, fmt.Sprintf("*%s*: %v", label(value.Name), value.Proposed))
	}
	return strings.Join(lines, "\n")
}

func facts(card channels.Card) string {
	lines := []string{"*Risk*: " + orWord(card.Risk, "not stated"), "*Who may answer*: " + strings.Join(card.Approvers,
		", ")}
	if !card.Deadline.IsZero() {
		at := card.Deadline.Unix()
		lines = append(lines, fmt.Sprintf("*Answer by*: <!date^%d^{date_short_pretty} at {time}|%s>", at,
			card.Deadline.UTC().Format("2 January 2006 15:04 UTC")))
	}
	return strings.Join(lines, "\n")
}

func outcome(card channels.Card) []any {
	switch {
	case card.State == store.CardExpired:
		return []any{section("The time to answer ran out, so nothing was sent.")}
	case card.State == store.CardVoided:
		return []any{section("Replaced: a value changed, so this card was replaced. " + linkTo(card.ReplacedBy))}
	case card.State == store.CardAnswered:
		return []any{section(answeredLine(card))}
	case card.HighRisk():
		return []any{section(channels.HighRiskLine + " <" + card.RunLink + "|Sign in and answer it in the console>.")}
	default:
		return []any{actions(card)}
	}
}

func answeredLine(card channels.Card) string {
	if len(card.Answers) == 0 {
		return decisionWord(card.Decision)
	}
	last := card.Answers[len(card.Answers)-1]
	return fmt.Sprintf("%s by %s through %s, <!date^%d^{date_short_pretty} at {time}|%s>", decisionWord(card.Decision),
		last.By, last.Via, last.At.Unix(), last.At.UTC().Format("2 January 2006 15:04 UTC"))
}

func decisionWord(decision string) string {
	if decision == store.ApprovalDeclined {
		return "Refused"
	}
	return "Approved"
}

func actions(card channels.Card) block {
	elements := []any{}
	for _, name := range card.Buttons() {
		elements = append(elements, button(card, name))
	}
	return block{keyType: "actions", "block_id": "baori_answer", "elements": elements}
}

func button(card channels.Card, name string) block {
	words := map[string]string{
		channels.PressApprove: "Approve", channels.PressRefuse: "Refuse",
		channels.PressChange: "Change",
	}
	b := block{keyType: "button", keyAction: name, keyValue: valueOf(card), keyText: text("plain_text", words[name])}
	switch name {
	case channels.PressApprove:
		b["style"] = "primary"
	case channels.PressRefuse:
		b["style"] = "danger"
		b["confirm"] = block{
			"title": text("plain_text", "Refuse this approval?"), keyText: text("plain_text",
				"The run stops and nothing is sent."),
			"confirm": text("plain_text", "Refuse"), "deny": text("plain_text", "Keep it open"),
		}
	}
	return b
}

func linkTo(ref string) string {
	channel, ts, found := strings.Cut(ref, ":")
	if !found {
		return "Answer on the new card below."
	}
	return fmt.Sprintf("<https://slack.com/archives/%s/p%s|See the new card>.", channel, strings.ReplaceAll(ts, ".", ""))
}

func label(name string) string {
	return strings.ToUpper(name[:1]) + name[1:]
}

func orWord(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

// escape keeps a value from being read as Slack markup.
func escape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(value)
}
