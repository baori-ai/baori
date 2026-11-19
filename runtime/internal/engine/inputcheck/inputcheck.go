// Package inputcheck checks a value against a JSON schema from a plan: a run input, an event payload, a write's input
// and an output, each as one sentence of what does not match.
package inputcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// ErrInput marks a run input or event payload that does not match its schema.
var ErrInput = errors.New("the input does not match the schema")

// Against validates a value against a schema from the plan; a plan with no schema there checks nothing.
func Against(rawSchema json.RawMessage, value any) error {
	if len(rawSchema) == 0 {
		return nil
	}
	compiled, err := schema.Compile("", rawSchema)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInput, err)
	}
	return validateWith(compiled, value)
}

// Compiled checks as Against does with each schema compiled once and kept, for an agent's input and output, which
// every run of the agent checks again. Its zero value is ready.
type Compiled struct {
	held sync.Map
}

// Check validates a value against the schema, compiling it on its first use.
func (c *Compiled) Check(rawSchema json.RawMessage, value any) error {
	if len(rawSchema) == 0 {
		return nil
	}
	held, found := c.held.Load(string(rawSchema))
	if !found {
		compiled, err := schema.Compile("", rawSchema)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInput, err)
		}
		held, _ = c.held.LoadOrStore(string(rawSchema), compiled)
	}
	compiled, _ := held.(*schema.Schema)
	return validateWith(compiled, value)
}

func validateWith(compiled *schema.Schema, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInput, err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("%w: %w", ErrInput, err)
	}
	problems := compiled.Validate(decoded)
	if len(problems) == 0 {
		return nil
	}
	sentences := make([]string, 0, len(problems))
	for _, problem := range problems {
		sentences = append(sentences, problem.String())
	}
	return fmt.Errorf("%w: %s", ErrInput, strings.Join(sentences, "; "))
}

// OutputRefused is the sentence of an agent's output that does not match its output schema.
func OutputRefused(agent string, err error) string {
	problem := strings.TrimPrefix(err.Error(), ErrInput.Error()+": ")
	return fmt.Sprintf("The output of %s does not match its output schema: %s. The output was held back and not "+
		"stored; fix what the agent returns.", agent, problem)
}
