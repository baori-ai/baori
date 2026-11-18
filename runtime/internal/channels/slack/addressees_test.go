package slack

import (
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
)

func TestAC8SlackShowsFromToAndCcInOrderAboveTheOtherValues(t *testing.T) {
	text := shown(t, channeltest.AddressedCard(2))
	from := strings.Index(text, "*From*: desk@example.com")
	to := strings.Index(text, "*To*: person0@example.com, person1@example.com")
	cc := strings.Index(text, "*Cc*: nobody named")
	amount := strings.Index(text, "*Amount*: 140")
	if from < 0 || to < from || cc < to || amount < cc {
		t.Errorf("got %s, want From, To and Cc in order above the amount", text)
	}
	if strings.Contains(text, channels.InConsole) {
		t.Errorf("got %s, want no console line for two people", text)
	}
}

func TestAC7ASlackCardPastItsLimitShowsTheCountAndSendsTheApproverToTheConsole(t *testing.T) {
	card := channeltest.AddressedCard(200)
	text := shown(t, card)
	for _, want := range []string{
		"*From*: desk@example.com", "*To*: 200 addresses", "*Cc*: nobody named",
		channels.InConsole, "<" + card.RunLink + "|Open the run page>.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("got %s, want it to hold %q", text, want)
		}
	}
	if strings.Contains(text, "person199@example.com") {
		t.Error("the card lists a name past its limit")
	}
}

func TestAC7NamesInTheNameAddressFormAreMeasuredAfterEscapingAndCountedBeforeSlacksCap(t *testing.T) {
	card := channeltest.Card()
	to := make([]string, 0, 68)
	for at := range 68 {
		to = append(to, fmt.Sprintf("Person Number %03d <person%03d@example.com>", at, at))
	}
	raw := strings.Join(to, ", ")
	card.Addressees = []channels.Addressee{
		{Label: "From", Names: []string{"Desk <desk@example.com>"}, Text: "Desk <desk@example.com>"},
		{Label: "To", Names: to, Text: raw},
	}
	if len(raw) >= addresseeLimit || len(escape(raw)) <= addresseeLimit {
		t.Fatalf("the row is %d long and %d escaped, want it under the cap only before escaping", len(raw),
			len(escape(raw)))
	}
	text := shown(t, card)
	for _, want := range []string{"*From*: Desk &lt;desk@example.com&gt;", "*To*: 68 addresses", channels.InConsole} {
		if !strings.Contains(text, want) {
			t.Errorf("got %s, want it to hold %q", text, want)
		}
	}
	for _, laid := range addresseeBlocks(card)[:1] {
		inner, _ := laid.(block)[keyText].(block)
		if words, _ := inner[keyText].(string); words == "" || len(words) > addresseeLimit {
			t.Errorf("a block passes Slack's cap of %d or is empty: %d", addresseeLimit, len(words))
		}
	}
}
