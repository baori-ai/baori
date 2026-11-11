package connector

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/mcp/client"
)

const (
	removed = "[TRACKER_TOKEN removed]"
	large   = `{"n":12345678901234567890,"t":"`
)

func trackerSecrets() Secrets {
	return Secrets{tokenKey: fakeToken}
}

func TestInv1SecretsAreReadByKeyNameFromTheEnvironmentOfTheGuard(t *testing.T) {
	if got := SecretsOf(Source{}, tracker); len(got) != 0 {
		t.Errorf("got %v, want none with no connections", got)
	}
	table := tableOf("http://localhost/mcp", localhost)
	got := SecretsOf(Source{Table: table, Env: set()}, tracker)
	if len(got) != 2 || got[tokenKey] != fakeToken || got[headerKey] != headerVal {
		t.Errorf("got %v, want each key the connection reads under its name", got)
	}
	if unset := SecretsOf(Source{Table: table, Env: envOf(nil)}, tracker); len(unset) != 0 {
		t.Errorf("got %v, want none for a key that is not set", unset)
	}
}

func TestInv1AKeyIsTakenOutOfEveryTextAndKeyOfAJsonValueHoweverItIsWritten(t *testing.T) {
	secrets := trackerSecrets()
	cases := map[string]struct{ raw, want string }{
		"a text":           {`"Bearer ` + fakeToken + `"`, `"Bearer ` + removed + `"`},
		"an escaped text":  {`{"a":"fake-key"}`, `{"a":"` + removed + `"}`},
		"a key":            {`{"` + fakeToken + `":1}`, `{"` + removed + `":1}`},
		"a list in a list": {`[[1,"` + fakeToken + `"],true,null]`, `[[1,"` + removed + `"],true,null]`},
		"no key in it":     {`{"b": 1.50, "a": "x"}`, `{"b": 1.50, "a": "x"}`},
		"a large number":   {large + fakeToken + `"}`, large + removed + `"}`},
		"not JSON":         {`{"a":"` + fakeToken, `{"a":"` + removed},
		"nothing":          {``, ``},
	}
	for name, tc := range cases {
		if got := string(secrets.JSON(json.RawMessage(tc.raw))); got != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
	}
	if got := string(Secrets{}.JSON(json.RawMessage(`"` + fakeToken + `"`))); got != `"`+fakeToken+`"` {
		t.Errorf("got %s, want the value untouched when the connection reads no key", got)
	}
}

func TestInv1AKeyIsTakenOutOfAToolListAndOfAnAnswer(t *testing.T) {
	secrets := trackerSecrets()
	listing := secrets.Listing(client.Listing{Protocol: "p", Tools: []client.Tool{{
		Name: "t_" + fakeToken, Description: "Sent " + fakeToken,
		InputSchema: json.RawMessage(`{"default":"` + fakeToken + `"}`),
	}}})
	tool := listing.Tools[0]
	if listing.Protocol != "p" || tool.Name != "t_"+removed || tool.Description != "Sent "+removed ||
		string(tool.InputSchema) != `{"default":"`+removed+`"}` || tool.OutputSchema != nil {
		t.Errorf("got %+v, want the key named in each place", listing)
	}
	result := secrets.Result(client.Result{
		Structured: json.RawMessage(`{"a":"` + fakeToken + `"}`),
		Content:    json.RawMessage(`[{"type":"text","text":"` + fakeToken + `"}]`), IsError: true,
	})
	if string(result.Structured) != `{"a":"`+removed+`"}` || result.Text() != removed || !result.IsError {
		t.Errorf("got %+v, want the key named in the answer", result)
	}
}
