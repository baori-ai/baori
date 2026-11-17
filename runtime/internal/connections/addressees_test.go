package connections_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	sendGrant   = "mail/send"
	copyField   = "copy"
	emailKind   = "email"
	readAccess  = "read"
	hiddenField = "hidden"
	replyField  = "reply"
	senderField = "sender"
)

func sendTools(addresses map[string]string, sender *connections.SentFrom) *connections.Tools {
	return &connections.Tools{Format: 1, Tools: map[string]connections.Tool{
		sendGrant: {
			Connection: mailConn, Source: connections.SourcePackage, Access: plan.AccessWrite,
			Input: json.RawMessage(`{"type":"object"}`), Addresses: addresses, Sender: sender,
		},
	}}
}

func sendStep() *plan.Step {
	return &plan.Step{ID: "send", Kind: plan.KindTool, Tool: sendGrant, Access: plan.AccessWrite}
}

func sendTable(endUser bool) *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		mailConn: {Driver: emailKind, EndUser: endUser, Mail: &connections.Mail{From: "desk@example.com"}},
	}}
}

type row struct {
	Label string
	Names []any
	Text  string
}

func rowsOf(t *testing.T, shows map[string]any) []row {
	t.Helper()
	listed, _ := shows[connections.AddresseesKey].([]any)
	rows := make([]row, 0, len(listed))
	for _, raw := range listed {
		one, _ := raw.(map[string]any)
		names, _ := one["names"].([]any)
		label, _ := one["label"].(string)
		text, _ := one["text"].(string)
		rows = append(rows, row{label, names, text})
	}
	return rows
}

func labelsOf(rows []row) string {
	labels := make([]string, 0, len(rows))
	for _, one := range rows {
		labels = append(labels, one.Label)
	}
	return strings.Join(labels, ",")
}

func TestAC8AddresseeRowsComeFromFirstThenToCcBccReplyToAndInviteesWhateverTheShows(t *testing.T) {
	tools := sendTools(map[string]string{
		"guests.email": "invitees", replyField: "replyTo", hiddenField: "bcc", copyField: "cc", "to": "to", "more": "to",
	}, &connections.SentFrom{Connection: "mail.from"})
	input := map[string]any{
		"to": []any{"ann@example.com"}, "more": "bo@example.com", copyField: []any{"cy@example.com"},
		hiddenField: "di@example.com", replyField: "ed@example.com",
		"guests": []any{map[string]any{"email": "fa@example.com"}},
	}
	shows := map[string]any{"amount": 12}
	got := tools.Addressed(sendStep(), shows, input, connections.Senders{Table: sendTable(false)})
	rows := rowsOf(t, got)
	if labels := labelsOf(rows); labels != "From,To,Cc,Bcc,Reply-To,Invitees" {
		t.Fatalf("the rows are %s", labels)
	}
	if rows[0].Text != "desk@example.com" || rows[1].Text != "bo@example.com, ann@example.com" {
		t.Errorf("the From and To rows are %v and %v", rows[0], rows[1])
	}
	if got["amount"] != 12 || len(shows) != 1 {
		t.Errorf("the shown values were not kept apart: %v, %v", got, shows)
	}
}

func TestAC6AnEmptyAddresseeReadsNobodyNamedAndAnUnreadableOneNotKnown(t *testing.T) {
	tools := sendTools(map[string]string{
		"to": "to", copyField: "cc", hiddenField: "bcc", replyField: "replyTo",
		"guests.email": "invitees",
	}, &connections.SentFrom{Field: senderField})
	input := map[string]any{
		"to": []any{}, copyField: map[string]any{"who": "x"}, hiddenField: []any{true}, replyField: " ",
		"guests": "everyone", senderField: 15551234567.0,
	}
	rows := rowsOf(t, tools.Addressed(sendStep(), nil, input, connections.Senders{}))
	want := []string{
		"15551234567", connections.NobodyNamed, connections.NotKnown, connections.NotKnown,
		connections.NobodyNamed, connections.NotKnown,
	}
	for at, one := range rows {
		if one.Text != want[at] {
			t.Errorf("row %s reads %q, want %q", one.Label, one.Text, want[at])
		}
	}
	if len(rows) != len(want) || len(rows[2].Names) != 0 {
		t.Errorf("the rows are %v", rows)
	}
}

func TestAC6TheSenderOfASignedInWriteNamesTheAccountOrIsNotKnown(t *testing.T) {
	signedIn := sendTools(map[string]string{"to": "to"}, &connections.SentFrom{SignedIn: true})
	fixed := sendTools(nil, &connections.SentFrom{Connection: "mail.reply"})
	for name, c := range map[string]struct {
		tools   *connections.Tools
		senders connections.Senders
		want    string
	}{
		"a person's account": {
			signedIn, connections.Senders{Table: sendTable(true), Person: "robin"}, "the signed-in account of robin",
		},
		"no person": {signedIn, connections.Senders{Table: sendTable(true)}, connections.NotKnown},
		"the installation": {
			signedIn, connections.Senders{Table: sendTable(false)}, "the account signed in to connection mail",
		},
		"no table":             {signedIn, connections.Senders{}, connections.NotKnown},
		"a setting not stated": {fixed, connections.Senders{Table: sendTable(false)}, connections.NotKnown},
		"a fixed From no table": {
			sendTools(nil, &connections.SentFrom{Connection: "mail.from"}),
			connections.Senders{},
			connections.NotKnown,
		},
	} {
		rows := rowsOf(t, c.tools.Addressed(sendStep(), nil, map[string]any{}, c.senders))
		if len(rows) == 0 || rows[0].Label != "From" || rows[0].Text != c.want {
			t.Errorf("%s: the rows are %v", name, rows)
		}
	}
}

func TestAC8AWriteThatAddressesNobodyOrIsNoPackageWriteKeepsItsShows(t *testing.T) {
	shows := map[string]any{"amount": 12}
	read := sendTools(map[string]string{"to": "to"}, nil)
	read.Tools[sendGrant] = connections.Tool{Source: connections.SourcePackage, Access: readAccess}
	for name, c := range map[string]struct {
		tools *connections.Tools
		step  *plan.Step
	}{
		"no declaration": {sendTools(nil, nil), sendStep()},
		"an empty one":   {sendTools(map[string]string{}, nil), sendStep()},
		"a read":         {read, sendStep()},
		"no step":        {sendTools(map[string]string{"to": "to"}, nil), nil},
		"a nil table":    {nil, sendStep()},
	} {
		input := map[string]any{"to": "a@example.com"}
		if got := c.tools.Addressed(c.step, shows, input, connections.Senders{}); !reflect.DeepEqual(got, shows) {
			t.Errorf("%s changed the shows: %v", name, got)
		}
	}
}

// addresseesRead reads every shipped package's tool blocks into the guard's own tool type and gives each declaration.
func addresseesRead(t *testing.T) map[string]any {
	t.Helper()
	found, err := filepath.Glob("../../../packages/connector-*/package.json")
	if err != nil || len(found) == 0 {
		t.Fatalf("no shipped package was found: %v", err)
	}
	read := map[string]any{}
	for _, path := range found {
		var manifest struct {
			Name  string `json:"name"`
			Baori struct {
				Tools map[string]connections.Tool `json:"tools"`
			} `json:"baori"`
		}
		data, _ := os.ReadFile(filepath.Clean(path))
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for name, tool := range manifest.Baori.Tools {
			if tool.Addresses != nil || tool.Sender != nil {
				read[manifest.Name+"/"+name] = map[string]any{"addresses": tool.Addresses, senderField: tool.Sender}
			}
		}
	}
	return read
}

// TestAC5GoReadsTheSameAddresseeFieldsAsTheFrameworkFromEveryShippedPackage holds what the guard reads to the record
// the framework's reader is held to as well.
func TestAC5GoReadsTheSameAddresseeFieldsAsTheFrameworkFromEveryShippedPackage(t *testing.T) {
	got, _ := json.Marshal(addresseesRead(t))
	recorded, err := os.ReadFile("testdata/addressees.json")
	if err != nil {
		t.Fatal(err)
	}
	var left, right any
	_ = json.Unmarshal(got, &left)
	_ = json.Unmarshal(recorded, &right)
	dropNull(left)
	if !reflect.DeepEqual(left, right) {
		t.Errorf("the guard reads %s", got)
	}
}

func dropNull(read any) {
	entries, _ := read.(map[string]any)
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		if fields[senderField] == nil {
			delete(fields, senderField)
		}
	}
}
