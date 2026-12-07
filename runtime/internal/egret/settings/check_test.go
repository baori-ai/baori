package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const exampleVersion = "examples/config-version/first-version.json"

// exampleDoc is the config version example as plain JSON, changed by edit.
func exampleDoc(t *testing.T, edit func(map[string]any)) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractRoot, exampleVersion))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// valueAt is the value entry at index i of a config version document.
func valueAt(doc map[string]any, i int) map[string]any {
	values, _ := doc["values"].([]any)
	entry, _ := values[i].(map[string]any)
	return entry
}

// @obligation AC-14
// The writer checks run again on a payload: the example passes, and a person, an address or a secret anywhere, a
// computed field and a broken chain field are each refused with their own code.
func TestAC14CheckConfigVersionRefusesPeopleSecretsAndComputedFields(t *testing.T) {
	if version, problems := CheckConfigVersion(exampleDoc(t, nil)); len(problems) > 0 || version.Agent != agentRefund {
		t.Fatalf("got %+v, want the example to pass", problems)
	}
	cases := []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{"a person as an approver role", func(d map[string]any) {
			valueAt(d, 4)["value"] = []any{"sara@example.test"}
		}, ProblemAddress},
		{"a phone number as a channel", func(d map[string]any) {
			valueAt(d, 5)["value"] = "+31 6 1234 5678"
		}, ProblemAddress},
		{"a token as a channel", func(d map[string]any) {
			valueAt(d, 5)["value"] = "sk-abcdefghijklmnopqrstuvwx"
		}, ProblemSecret},
		{"a secret-named field on a value", func(d map[string]any) { valueAt(d, 0)["api_key"] = "x" }, ProblemSecret},
		{"a person field on the document", func(d map[string]any) { d["email"] = "x" }, ProblemAddress},
		{"an owner confirmation in the document", func(d map[string]any) {
			d["owner_confirmed"] = true
		}, ProblemComputedField},
		{"a class in the document", func(d map[string]any) { d["class"] = "narrowing" }, ProblemComputedField},
		{"a previous at sequence 1", func(d map[string]any) { d["previous"] = "sha256:" + hex64("a") }, ProblemPreviousFirst},
		{"no previous at sequence 2", func(d map[string]any) { d["sequence"] = 2 }, ProblemPreviousNeeded},
		{"a made_for label", func(d map[string]any) { d["made_for"] = "r-2026-12" }, ProblemMadeFor},
		{"an unknown key", func(d map[string]any) { valueAt(d, 0)["key"] = "budget.year.money" }, ProblemKeyUnknown},
		{"a target on an agent setting", func(d map[string]any) { valueAt(d, 1)["target"] = "x" }, ProblemTarget},
		{"an unknown top field", func(d map[string]any) { d["note"] = "hello" }, ProblemShape},
	}
	for _, c := range cases {
		_, problems := CheckConfigVersion(exampleDoc(t, c.edit))
		if len(problems) == 0 || problems[0].Code != c.want {
			t.Errorf("%s: got %+v, want %s first", c.name, problems, c.want)
		}
	}
	if _, problems := CheckConfigVersion([]byte("not json")); len(problems) != 1 || problems[0].Code != ProblemShape {
		t.Fatalf("got %+v, want settings-shape", problems)
	}
}

// hex64 is 64 hex digits of one character.
func hex64(digit string) string {
	out := ""
	for range 64 {
		out += digit
	}
	return out
}
