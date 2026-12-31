// Package disclosure says to a person that they talk to an AI agent, at the top of the first message of a conversation
// and again whenever a first contact cannot be proved. It reads only what runs already keep: baori has no list of the
// people it told.
package disclosure

import (
	"encoding/json"
	"html"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// gap stands between the sentence and the message it opens.
const gap = "\n\n"

// The markups an added sentence is escaped for, as an input names them.
const (
	markupHTML     = "HTML"
	markupMarkdown = "MarkdownV2"
)

// reserved are the characters MarkdownV2 reads as formatting unless a backslash stands before them.
const reserved = "_*[]()~`>#+-=|{}.!\\"

// Sentence is what the agent of a top plan tells people, empty when its build turned that off or said nothing of it.
func Sentence(top *plan.Plan) string {
	if top == nil || len(top.Manifest) == 0 {
		return ""
	}
	var manifest struct {
		Disclosure struct {
			On       bool   `json:"on"`
			Sentence string `json:"sentence"`
		} `json:"disclosure"`
	}
	if json.Unmarshal(top.Manifest, &manifest) != nil || !manifest.Disclosure.On {
		return ""
	}
	return manifest.Disclosure.Sentence
}

// message is one write that says something to people, its input and the sentence as its markup needs it.
type message struct {
	says     *connections.Says
	input    map[string]any
	text     string
	sentence string
}

// messageOf reads the message of a write, and tells whether it is one: its tool says where its words are, the input
// holds text there and the write reaches a person outside.
func messageOf(tool connections.Tool, input any, sentence string) (message, bool) {
	object, isObject := input.(map[string]any)
	if tool.Says == nil || !isObject || sentence == "" || !reaches(tool.Says, object) {
		return message{}, false
	}
	held, _ := bind.At(object, tool.Says.Field)
	text, isText := held.(string)
	if !isText {
		return message{}, false
	}
	return message{says: tool.Says, input: object, text: text, sentence: marked(tool.Says, object, sentence)}, true
}

// reaches says whether a write is read by a person outside, by the switch its package names, such as a public reply on
// a ticket and not an internal note.
func reaches(says *connections.Says, input map[string]any) bool {
	if says.When == nil {
		return true
	}
	held, _ := bind.At(input, says.When.Field)
	return held == says.When.Equals
}

func marked(says *connections.Says, input map[string]any, sentence string) string {
	if says.Markup == "" {
		return sentence
	}
	markup, _ := bind.At(input, says.Markup)
	switch markup {
	case markupHTML:
		return html.EscapeString(sentence)
	case markupMarkdown:
		return escaped(sentence)
	}
	return sentence
}

func escaped(sentence string) string {
	var out strings.Builder
	for _, char := range sentence {
		if strings.ContainsRune(reserved, char) {
			out.WriteByte('\\')
		}
		out.WriteRune(char)
	}
	return out.String()
}

// told says whether the message opens with the sentence.
func (m message) told() bool { return strings.HasPrefix(m.text, m.sentence) }

// opened is the input with the sentence at the top of its message, in a copy. One that has it is given back as it is.
func (m message) opened() map[string]any {
	if m.told() {
		return m.input
	}
	return bind.Apply(m.input, map[string]any{m.says.Field: m.sentence + gap + m.text})
}

// conversation names who a message goes to, by its connection and the values its package says name them. It is only
// ever compared, never kept.
func conversation(tool connections.Tool, input map[string]any) string {
	paths := slices.Clone(tool.Says.Within)
	for path := range tool.Addresses {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	named := []any{tool.Connection}
	for _, path := range paths {
		named = append(named, valuesAt(input, strings.Split(path, ".")))
	}
	key, err := json.Marshal(named)
	if err != nil {
		return ""
	}
	return string(key)
}

// valuesAt gathers what a dotted path holds, through objects and lists alike, leaving out what is not there.
func valuesAt(value any, path []string) []any {
	if list, isList := value.([]any); isList {
		found := []any{}
		for _, item := range list {
			found = append(found, valuesAt(item, path)...)
		}
		return found
	}
	if len(path) == 0 {
		if value == nil {
			return nil
		}
		return []any{value}
	}
	object, _ := value.(map[string]any)
	inner, held := object[path[0]]
	if !held {
		return nil
	}
	return valuesAt(inner, path[1:])
}
