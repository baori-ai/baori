package research

import (
	"encoding/json"
	"errors"
)

// The names a research step's own steps read beside the context before it (B16).
const (
	NameQuestion = "question"
	NameRound    = "round"
	NamePrevious = "previous"
	NameAnswers  = "answers"
	NameGaps     = "gaps"
)

// ErrShape is a research step without its three steps, which a checked plan never has.
var ErrShape = errors.New("a research step needs its split, branch and join steps")

// Plain gives a value as the context keeps JSON: maps, lists, strings and numbers.
func Plain(value any) any {
	var out any
	encoded, _ := json.Marshal(value)
	_ = json.Unmarshal(encoded, &out)
	return out
}

// QuestionsOf reads the split's small questions: its questions field, or the list it gave.
func QuestionsOf(value any) []string {
	if fields, ok := value.(map[string]any); ok {
		value = fields["questions"]
	}
	list, _ := value.([]any)
	out := make([]string, 0, len(list))
	for _, q := range list {
		if text, ok := q.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// JoinedOf reads the join's output: again true asks another round; its answer field, else the whole output, is the
// answer.
func JoinedOf(value any) Joined {
	fields, ok := value.(map[string]any)
	if !ok {
		return Joined{Answer: value}
	}
	again, _ := fields["again"].(bool)
	if answer, has := fields["answer"]; has {
		return Joined{Again: again, Answer: answer}
	}
	if again {
		return Joined{Again: true}
	}
	return Joined{Answer: value}
}
