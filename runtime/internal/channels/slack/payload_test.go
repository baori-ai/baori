package slack

import (
	"errors"
	"net/url"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

func form(payload string) []byte {
	return []byte(url.Values{"payload": {payload}}.Encode())
}

func TestINV5APressNamesOnlyItsApprovalAndRevision(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{"not a form", []byte("%zz")},
		{"not JSON", form("{")},
		{"another type", form(`{"type":"shortcut"}`)},
		{
			"two actions",
			form(`{"type":"block_actions","actions":[{"action_id":"approve","value":"apr_1:1"},` +
				`{"action_id":"approve","value":"apr_1:1"}]}`),
		},
		{"another action", form(`{"type":"block_actions","actions":[{"action_id":"delete","value":"apr_1:1"}]}`)},
		{"a value with no revision", form(`{"type":"block_actions","actions":[{"action_id":"approve","value":"apr_1"}]}`)},
		{"a value with no approval", form(`{"type":"block_actions","actions":[{"action_id":"approve","value":":1"}]}`)},
		{"another view", form(`{"type":"view_submission","view":{"callback_id":"other","private_metadata":"apr_1:1"}}`)},
		{"a view with no metadata", form(`{"type":"view_submission","view":{"callback_id":"baori_change"}}`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Pressed(c.body); !errors.Is(err, channels.ErrNotAPress) {
				t.Errorf("got %v, want ErrNotAPress", err)
			}
		})
	}
}

func TestAC19ASubmissionCarriesEveryFieldItHolds(t *testing.T) {
	press, err := Pressed(form(`{"type":"view_submission","user":{"id":"U01"},"view":{"callback_id":"baori_change",` +
		`"private_metadata":"apr_1:2","state":{"values":{"amount":{"value":{"value":" 120 "}},` +
		`"email":{"value":{"value":"x"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if press.Change["amount"] != "120" || press.Change["email"] != "x" || press.Revision != 2 {
		t.Errorf("got %+v, want both fields so the desk can refuse the extra one", press)
	}
}
