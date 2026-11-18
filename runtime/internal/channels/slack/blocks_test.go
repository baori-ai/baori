package slack

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func shown(t *testing.T, card channels.Card) string {
	t.Helper()
	return string(encoded(Message("#refund-approvals", card)))
}

func TestACardShowsWhatAPersonNeedsAndNoMore(t *testing.T) {
	text := shown(t, channeltest.Card())
	for _, want := range []string{
		"Approve the refund", "Agent refund, run run_1", "*Amount*: 140", "*Risk*: medium",
		"*Who may answer*: support-lead", "<!date^1793800800^{date_short_pretty} at {time}|",
		"<http://127.0.0.1:4317/?run=run_1|Open the run page>",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("AC-38: got %s, want it to hold %q", text, want)
		}
	}
	for _, button := range []string{`"action_id":"approve"`, `"action_id":"refuse"`, `"action_id":"change"`} {
		if !strings.Contains(text, button) {
			t.Errorf("FR-8: got %s, want the button %s", text, button)
		}
	}
	if !strings.Contains(text, `"confirm":{"confirm"`) || !strings.Contains(text, `"value":"apr_1:1"`) {
		t.Errorf("FR-8: got %s, want refuse to ask through a confirm and each button to carry the approval only", text)
	}
}

func TestCardStatesShowNoStaleButton(t *testing.T) {
	high := channeltest.Card()
	high.Risk = "high"
	expired := channeltest.Card()
	expired.State = store.CardExpired
	voided := channeltest.Card().Voided("C0FAKE:1793714400.000002")
	answered := channeltest.Card()
	answered.State, answered.Decision = store.CardAnswered, store.ApprovalApproved
	answered.Values[0].Approved, answered.Values[0].Changed = 120.0, true
	answered.Answers = []channels.Answered{{
		By: "sara", Decision: store.ApprovalApproved, Via: "slack",
		At: time.Unix(1793714460, 0),
	}}
	refused := channeltest.Card()
	refused.State, refused.Decision = store.CardAnswered, store.ApprovalDeclined
	bare := channeltest.Card()
	bare.State, bare.Decision = store.CardAnswered, store.ApprovalApproved
	cases := []struct {
		name string
		card channels.Card
		want string
	}{
		{"AC-21: a high-risk card has the run page only", high, "answered in the console after you sign in again"},
		{"AC-27: an expired card says so", expired, "The time to answer ran out, so nothing was sent."},
		{
			"AC-27: a voided card says replaced and links the new card", voided,
			"https://slack.com/archives/C0FAKE/p1793714400000002",
		},
		{"AC-3: an answered card shows proposed beside approved", answered, "*Amount*: proposed 140, approved 120"},
		{"FR-11: an answered card says by whom and through which channel", answered, "Approved by sara through slack"},
		{"a refused card says refused", refused, "Refused"},
		{"an answer with no record still says the decision", bare, "Approved"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := shown(t, c.card)
			if !strings.Contains(text, c.want) || strings.Contains(text, `"type":"actions"`) {
				t.Errorf("got %s, want %q and no buttons", text, c.want)
			}
		})
	}
}

func TestAC10ACardOfTwoApprovalsShowsItsProgress(t *testing.T) {
	card := channeltest.Card()
	card.Count, card.Values = 2, nil
	card.Answers = []channels.Answered{{By: "sara", Decision: store.ApprovalApproved, Via: "slack"}}
	text := shown(t, card)
	if !strings.Contains(text, "1 of 2 approved, by sara") || strings.Contains(text, `"action_id":"change"`) {
		t.Errorf("got %s, want the progress and no change button", text)
	}
}

func TestAValueIsNeverReadAsMarkup(t *testing.T) {
	card := channeltest.Card()
	card.Title, card.Risk, card.Deadline = "Refund <!channel> & co", "", time.Time{}
	text := shown(t, card)
	if !strings.Contains(text, "Refund &lt;!channel&gt; &amp; co") || !strings.Contains(text, "not stated") {
		t.Errorf("got %s, want the title escaped", text)
	}
	if strings.Contains(text, "Answer by") {
		t.Errorf("got %s, want no deadline line", text)
	}
	if got := linkTo("no-ref"); !strings.Contains(got, "new card") {
		t.Errorf("got %q, want a sentence", got)
	}
}

func TestFR14TheModalHoldsExactlyTheFieldsAPersonMayChange(t *testing.T) {
	data := string(encoded(Modal("t1", channeltest.Card())))
	for _, want := range []string{
		`"block_id":"amount"`, `"initial_value":"140"`, `"private_metadata":"apr_1:1"`,
		`"trigger_id":"t1"`,
	} {
		if !strings.Contains(data, want) {
			t.Errorf("got %s, want %s", data, want)
		}
	}
	if strings.Count(data, `"type":"input"`) != 1 {
		t.Errorf("got %s, want one input", data)
	}
	want := `{"errors":{"amount":"Give a number."},"response_action":"errors"}`
	if got := string(FieldErrors(map[string]string{"amount": "Give a number."})); got != want {
		t.Errorf("got %s", got)
	}
}

func TestAC33AHighRiskSlackCardSaysToSignInAgainAndLinksTheConsole(t *testing.T) {
	card := channeltest.Card()
	card.Risk = "high"
	text := shown(t, card)
	want := channels.HighRiskLine + " <" + card.RunLink + "|Sign in and answer it in the console>."
	if !strings.Contains(text, want) || strings.Contains(text, `"type":"actions"`) {
		t.Errorf("got %s, want %q and no buttons", text, want)
	}
}
