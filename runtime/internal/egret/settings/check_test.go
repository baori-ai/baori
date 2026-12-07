package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	for _, c := range append(cases, entryCases()...) {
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

// checkCase is one edit of the example and the problem code it must lead with.
type checkCase = struct {
	name string
	edit func(map[string]any)
	want string
}

// entryCases are the value entry and chain refusals: an entry that is not an object, a value left out, a type that is
// not the declared one, a key set twice, a key left out, a sequence that is not a whole number, a previous that is not
// a digest, and a secret written as a long run of letters and digits.
func entryCases() []checkCase {
	return []checkCase{
		{"an entry that is not an object", func(d map[string]any) {
			d["values"] = append(d["values"].([]any), "pause")
		}, ProblemShape},
		{"a value left out", func(d map[string]any) { delete(valueAt(d, 6), "value") }, ProblemValueMissing},
		{"another type", func(d map[string]any) { valueAt(d, 6)["type"] = "integer" }, ProblemTypeMismatch},
		{"a type that is not text", func(d map[string]any) { valueAt(d, 6)["type"] = true }, ProblemTypeMismatch},
		{"a key set twice", func(d map[string]any) {
			d["values"] = append(d["values"].([]any), valueAt(d, 6))
		}, ProblemDuplicate},
		{"a key left out", func(d map[string]any) { delete(valueAt(d, 6), "key") }, ProblemKeyUnknown},
		{"a sequence of one and a half", func(d map[string]any) { d["sequence"] = 1.5 }, ProblemSequence},
		{"a previous that is not a digest", func(d map[string]any) {
			d["sequence"], d["previous"] = 2, "version-one"
		}, ProblemPreviousDigest},
		{"a long run of letters and digits as a channel", func(d map[string]any) {
			valueAt(d, 5)["value"] = "abcdefghijklmnopqrstuvwxyz0123456789"
		}, ProblemSecret},
	}
}

// @obligation AC-14
// TestAC14TheSentencesNameTheValueAndTheFix proves the sentences say what was written: a sequence as its number, a
// key left out as undefined, a type that is not text as JSON, and an address in a switch with the person fix.
func TestAC14TheSentencesNameTheValueAndTheFix(t *testing.T) {
	for _, c := range []checkCase{
		{"sequence is 1.5.", func(d map[string]any) { d["sequence"] = 1.5 }, ""},
		{"undefined is not in the settings table.", func(d map[string]any) { delete(valueAt(d, 6), "key") }, ""},
		{"not true.", func(d map[string]any) { valueAt(d, 6)["type"] = true }, ""},
		{fixes["person"], func(d map[string]any) { valueAt(d, 6)["value"] = "sara@x.test" }, ""},
	} {
		_, problems := CheckConfigVersion(exampleDoc(t, c.edit))
		if len(problems) == 0 || !strings.Contains(problems[0].Message, c.name) {
			t.Errorf("got %+v, want a sentence holding %q", problems, c.name)
		}
	}
}
