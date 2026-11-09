package connections

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// A byte copy of packages/contract/schema/connections.json, because go:embed cannot reach outside this module. A test
// holds the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../packages/contract/schema/connections.json connections.schema.json
//go:embed connections.schema.json
var contractSchema []byte

// ErrInvalid marks a connections file the guard will not read.
var ErrInvalid = errors.New("the connections file cannot be read")

func formatOf(value any) (float64, error) {
	document, ok := value.(map[string]any)
	format, stated := document["format"].(float64)
	if !ok || !stated {
		return 0, fmt.Errorf("%w: it states no format, run baori build again", ErrInvalid)
	}
	return format, nil
}

// Parse checks the format version first, then the document against the contract, and decodes it.
func Parse(data []byte) (*Table, error) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("%w: it is not valid JSON: %w", ErrInvalid, err)
	}
	format, err := formatOf(value)
	if err != nil {
		return nil, err
	}
	if format != Format {
		return nil, fmt.Errorf("%w: it is format %v and this guard reads format %d, "+
			"so build with the baori that matches this guard", ErrInvalid, format, Format)
	}
	compiled, err := schema.Compile("", contractSchema, plan.ContractSchema())
	if err != nil {
		return nil, fmt.Errorf("%w: the guard's connections schema does not compile: %w", ErrInvalid, err)
	}
	if problems := compiled.Validate(value); len(problems) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, problems[0].Named())
	}
	var table Table
	if err := json.Unmarshal(data, &table); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return &table, nil
}

// Load reads and parses a connections file. An empty path is the empty table, which reaches nothing.
func Load(path string) (*Table, error) {
	if path == "" {
		return &Table{Format: Format}, nil
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s, run baori build first: %w", ErrInvalid, path, err)
	}
	table, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return table, nil
}
