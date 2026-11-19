package plan

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// A byte copy of packages/contract/schema/plan.json, because go:embed cannot reach outside this module. A test holds
// the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../packages/contract/schema/plan.json plan.schema.json
//go:embed plan.schema.json
var contractSchema []byte

// ContractSchema is the embedded copy of the plan schema, for a document whose $ref reaches into it.
func ContractSchema() []byte {
	return contractSchema
}

// ErrInvalid marks a plan file that breaks the contract's plan schema.
var ErrInvalid = errors.New("the plan does not match the contract")

// ErrSchema marks an embedded schema the guard cannot compile. It is never a verdict on a plan: no plan is valid then.
var ErrSchema = errors.New("the guard's plan schema does not compile")

// SchemaCompiles says whether the embedded schema can check anything at all. The guard asks this before it loads any
// plan, so it refuses to start on a schema that does not compile even with an empty plans directory.
func SchemaCompiles() error {
	_, err := validatorOf(contractSchema)
	return err
}

// validatorOf compiles a schema document and gives the check to run over a plan file's raw bytes. It refuses on the
// first problem, in the order schema.Validate states, with a sentence naming the path and the value.
func validatorOf(document []byte) (func(data []byte) error, error) {
	compiled, err := schema.CompileWithFormats("", document)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSchema, err)
	}
	return func(data []byte) error {
		var value any
		if err := json.Unmarshal(data, &value); err != nil {
			return fmt.Errorf("%w: it is not valid JSON: %w", ErrInvalid, err)
		}
		if problems := compiled.Validate(value); len(problems) > 0 {
			return fmt.Errorf("%w: %s", ErrInvalid, problems[0].Named())
		}
		return nil
	}, nil
}

// Validate checks a plan file's raw bytes against the contract's plan schema. It reads the file as written: decoding
// into a Plan first would hide a field in the wrong case, since the Go decoder ignores case. It is not part of Decode,
// because Decode also reads back the stored plan of a run, and hand-written engine plans never come through a file.
func Validate(data []byte) error {
	check, err := validatorOf(contractSchema)
	if err != nil {
		return err
	}
	return check(data)
}

// DeclaredAgent reads the agent name a raw plan file declares, when it holds one that matches the contract's pattern.
func DeclaredAgent(data []byte) (string, bool) {
	var head struct {
		Agent any `json:"agent"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return "", false
	}
	name, ok := head.Agent.(string)
	if !ok {
		return "", false
	}
	shortName, err := schema.Compile("#/$defs/shortName", contractSchema)
	if err != nil || len(shortName.Validate(name)) > 0 {
		return "", false
	}
	return name, true
}

// ErrLoop marks a loop step the contract does not allow: a lane count on a loop that goes through its list in order.
var ErrLoop = errors.New("the loop step is not allowed")

// checkLoops refuses a reduce with a lane count, in a hand-written plan the schema never saw. A reduce runs one item
// at a time, always; the schema refuses the same field in a plan file.
func checkLoops(p *Plan) error {
	var found error
	Walk(p, func(path string, s *Step) {
		if s.Kind == KindReduce && s.Concurrency != 0 && found == nil {
			found = fmt.Errorf("%w: step %s goes through its list in order and runs one item at a time, "+
				"so it takes no lane count", ErrLoop, path)
		}
	})
	return found
}
