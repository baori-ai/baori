package answering

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrSettleOutput refuses a settlement of a write as happened whose output is missing a field the step's output
// schema requires, or holds one of the wrong shape. The write stays parked.
var ErrSettleOutput = errors.New("the settlement does not give the write's output")

// Needs gives the fields a step's output schema requires at its top level, sorted: what a person settling the write
// as happened supplies, because later steps read them. A schema that requires nothing needs nothing.
func Needs(output json.RawMessage) []string {
	var described struct {
		Required []string `json:"required"`
	}
	_ = json.Unmarshal(output, &described)
	needed := slices.Clone(described.Required)
	slices.Sort(needed)
	return needed
}

// Settled checks the output a person supplied for a write that happened against the step's output schema, and gives
// the value to save. With nothing required and nothing supplied it gives nothing. The sentence names exactly the
// missing or wrong fields and never their values.
func Settled(output json.RawMessage, supplied map[string]any) (map[string]any, error) {
	needs := Needs(output)
	if len(needs) == 0 && len(supplied) == 0 {
		return nil, nil
	}
	missing := []string{}
	for _, field := range needs {
		if _, ok := supplied[field]; !ok {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: it needs %s", ErrSettleOutput, strings.Join(missing, ", "))
	}
	compiled, err := schema.Compile("", output)
	if err != nil {
		return nil, fmt.Errorf("%w: the step's output schema cannot be read", ErrSettleOutput)
	}
	if problems := compiled.Validate(supplied); len(problems) > 0 {
		wrong := make([]string, 0, len(problems))
		for _, problem := range problems {
			wrong = append(wrong, problem.String())
		}
		return nil, fmt.Errorf("%w: %s", ErrSettleOutput, strings.Join(wrong, "; "))
	}
	return supplied, nil
}

// Outcome is the status a settled write's operation takes: done when it happened, failed when it did not.
func Outcome(happened bool) string {
	if happened {
		return store.OpDone
	}
	return store.OpFailed
}

// Saved is the value kept under a settled write's key: the output a person supplied, checked against the step's
// output schema, or who settled it when the schema requires nothing. A write that did not happen keeps none.
func Saved(output json.RawMessage, happened bool, by string, supplied map[string]any) (any, error) {
	if !happened {
		return nil, nil
	}
	kept, err := Settled(output, supplied)
	if err != nil || kept != nil {
		return kept, err
	}
	return map[string]any{"settledBy": by, "happened": true}, nil
}

// Ended is the result a settled write leaves on its step: done with the value kept, or a failure with no fallback when
// the person said it did not happen.
func Ended(parked store.StepResult, happened bool, by string, output any) store.StepResult {
	res := parked
	res.Status, res.Error, res.Output = events.StatusDone, "", output
	if !happened {
		res.Status, res.Error = events.StatusFailed, "the write did not happen, "+by+" said so"
		res.Output, res.NoFallback = nil, true
	}
	return res
}
