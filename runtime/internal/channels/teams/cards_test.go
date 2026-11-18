package teams

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const parcel = "late parcel"

func shown(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func TestAC43ASlackAndATeamsCardShowTheSameContentAndButtons(t *testing.T) {
	card := channeltest.Card()
	card.Values = append(card.Values, channels.Value{Name: "note", Proposed: parcel, Approved: parcel})
	inSlack, inTeams := shown(slack.Blocks(card)), shown(Card(card))
	for _, fact := range []string{
		"Approve the refund", "Agent refund, run run_1", "Amount", "140", "Note", parcel, "Risk", "medium",
		"Who may answer", "support-lead", "Answer by", card.RunLink, "for the details.",
	} {
		if !strings.Contains(inSlack, fact) || !strings.Contains(inTeams, fact) {
			t.Errorf("got %q in Slack %t and Teams %t, want it in both", fact, strings.Contains(inSlack, fact),
				strings.Contains(inTeams, fact))
		}
	}
	verbs := []string{}
	for _, action := range Card(card)["actions"].([]any) {
		data := action.(block)[keyData].(block)
		verbs = append(verbs, verbOf(action.(block), data))
		if data[keyMeta] != "apr_1:1" {
			t.Errorf("got %v, want the approval and revision only", data)
		}
	}
	if !slices.Equal(verbs, card.Buttons()) {
		t.Errorf("got %v, want the buttons %v", verbs, card.Buttons())
	}
}

func verbOf(action, data block) string {
	if verb, isExecute := action[keyVerb].(string); isExecute {
		return verb
	}
	return data[keyVerb].(string)
}

func TestAC43TheChangeFormHoldsTheSameFieldsAsSlacksModal(t *testing.T) {
	card := channeltest.Card()
	var form struct {
		Task struct {
			Value struct {
				Card struct {
					Content struct {
						Body []struct {
							ID    string `json:"id"`
							Value string `json:"value"`
						} `json:"body"`
					} `json:"content"`
				} `json:"card"`
			} `json:"value"`
		} `json:"task"`
	}
	if err := json.Unmarshal(Form(card), &form); err != nil {
		t.Fatal(err)
	}
	inputs := form.Task.Value.Card.Content.Body
	modal := shown(slack.Modal("t1", card))
	if len(inputs) != 1 || inputs[0].ID != "amount" || inputs[0].Value != "140" ||
		!strings.Contains(modal, `"block_id":"amount"`) {
		t.Errorf("got %+v and %s, want the one field a person may change in both", inputs, modal)
	}
}

func TestEveryCardStateShowsWhatSlackShows(t *testing.T) {
	at := time.Unix(1793714400, 0)
	cases := map[string]func(*channels.Card){
		"The time to answer ran out": func(c *channels.Card) { c.State = store.CardExpired },
		"this card was replaced":     func(c *channels.Card) { *c = c.Voided("19:x;messageid=2") },
		"Refused by sara through teams, {{DATE(2026": func(c *channels.Card) {
			c.State, c.Decision = store.CardAnswered, store.ApprovalDeclined
			c.Answers = []channels.Answered{{By: "sara", Decision: store.ApprovalDeclined, Via: "teams", At: at}}
		},
		"Approved":                    func(c *channels.Card) { c.State = store.CardAnswered },
		"answered in the console aft": func(c *channels.Card) { c.Risk = "high" },
		"1 of 2 approved, by maya":    func(c *channels.Card) { c.Count, c.Answers = 2, []channels.Answered{{By: "maya"}} },
		"Risk**: not stated":          func(c *channels.Card) { c.Risk, c.Deadline = "", time.Time{} },
		"proposed 140, approved 120":  func(c *channels.Card) { c.Values[0].Approved, c.Values[0].Changed = 120.0, true },
		`Approve \\*now\\*`:           func(c *channels.Card) { c.Title = "Approve *now*" },
		`"0 of 2 approved","type"`:    func(c *channels.Card) { c.Count = 2 },
	}
	for want, change := range cases {
		card := channeltest.Card()
		change(&card)
		if got := shown(Card(card)); !strings.Contains(got, want) {
			t.Errorf("got %s, want %q", got, want)
		}
	}
	if label("") != "Value" {
		t.Error("got another label for a field with no name")
	}
}

func TestAC33AHighRiskTeamsCardSaysToSignInAgainAndLinksTheConsole(t *testing.T) {
	card := channeltest.Card()
	card.Risk = "high"
	got := shown(Card(card))
	want := channels.HighRiskLine + " [Sign in and answer it in the console](" + card.RunLink + ")."
	if !strings.Contains(got, want) || strings.Contains(got, "Action.Execute") {
		t.Errorf("got %s, want %q and no buttons", got, want)
	}
}
