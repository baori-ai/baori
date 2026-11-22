package lessons

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// personKeys are the words in a field name that say the field holds a person.
func personKeys() []string {
	return []string{"name", "email", "customer", "person", "user", "contact", "owner", "client", "employee"}
}

// RunNames is the NameSource over the run source: the actors and answerers of each run, and the text values of the
// input fields whose names say they hold a person.
type RunNames struct {
	Runs learning.RunSource
}

var _ NameSource = RunNames{}

func personKey(key string) bool {
	lower := strings.ToLower(key)
	for _, word := range personKeys() {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func collect(value any, held bool, into *[]string) {
	switch v := value.(type) {
	case string:
		if held {
			*into = append(*into, v)
		}
	case map[string]any:
		for key, inner := range v {
			collect(inner, held || personKey(key), into)
		}
	case []any:
		for _, inner := range v {
			collect(inner, held, into)
		}
	}
}

// Names gives the names found in the evidence runs.
func (n RunNames) Names(ctx context.Context, _ string, runs []string) ([]string, error) {
	names := []string{}
	for _, id := range runs {
		run, steps, err := n.Runs.Load(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("reading run %s: %w", id, err)
		}
		names = append(names, run.Actor.Name)
		var plain any
		data, _ := json.Marshal(run.Input)
		_ = json.Unmarshal(data, &plain)
		collect(plain, false, &names)
		for _, step := range steps {
			if step.Answered == nil {
				continue
			}
			for _, answer := range step.Answered.Answers {
				names = append(names, answer.By, answer.Person)
			}
		}
	}
	return names, nil
}
