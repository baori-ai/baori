package disclosure

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// ErrTooLong marks a message that fits its tool alone and no longer fits with the sentence at its top.
var ErrTooLong = errors.New("the message is too long with the AI disclosure")

type tooLong struct{ sentence string }

func (e tooLong) Error() string { return e.sentence }

func (e tooLong) Unwrap() error { return ErrTooLong }

// TooLong refuses a write whose message fits its tool as it was mapped and not with the sentence Told put there. The
// tool would refuse it too, but only when it is sent, after a person approved it, and without naming the sentence.
func (t Teller) TooLong(w Writing, told any) error {
	tool, _ := t.toolAt(w.Top, w.Path)
	mapped, ok := messageOf(tool, w.Input, Sentence(w.Top))
	opened, _ := messageOf(tool, told, Sentence(w.Top))
	if !ok || mapped.told() || !opened.told() {
		return nil
	}
	most, limited := longest(tool)
	length := utf8.RuneCountInString(opened.text)
	if !limited || length <= most || utf8.RuneCountInString(mapped.text) > most {
		return nil
	}
	return tooLong{fmt.Sprintf("the message %s of %s is %d characters with %q before it, and %s takes %d: shorten the "+
		"message, or reword disclosure in baori.config.ts", tool.Says.Field, w.Path, length, opened.sentence,
		t.nameAt(w), most)}
}

// longest is how many characters the input schema of a tool gives its message, and whether it says so.
func longest(tool connections.Tool) (int, bool) {
	var at map[string]any
	if json.Unmarshal(tool.Input, &at) != nil {
		return 0, false
	}
	for _, name := range strings.Split(tool.Says.Field, ".") {
		properties, _ := at["properties"].(map[string]any)
		at, _ = properties[name].(map[string]any)
	}
	most, limited := at["maxLength"].(float64)
	return int(most), limited
}
