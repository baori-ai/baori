package models

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// A byte copy of packages/contract/schema/models.json, because go:embed cannot reach outside this module. A test holds
// the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../packages/contract/schema/models.json models.schema.json
//go:embed models.schema.json
var contractSchema []byte

// ErrInvalid marks a models file the guard will not read.
var ErrInvalid = errors.New("the models file cannot be read")

const latest = "-latest"

// Parse checks the format version first, then the document against the contract, and decodes it.
func Parse(data []byte) (*Table, error) {
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("%w: it is not valid JSON: %w", ErrInvalid, err)
	}
	if format, stated := value["format"].(float64); !stated || format != Format {
		return nil, fmt.Errorf("%w: it is not format %d, so build with the baori that matches this guard",
			ErrInvalid, Format)
	}
	compiled, err := schema.Compile("", contractSchema)
	if err != nil {
		return nil, fmt.Errorf("%w: the guard's models schema does not compile: %w", ErrInvalid, err)
	}
	if problems := compiled.Validate(value); len(problems) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, problems[0].Named())
	}
	var table Table
	if err := json.Unmarshal(data, &table); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return &table, pinned(&table)
}

func pinned(t *Table) error {
	for name, entries := range t.Models {
		for _, entry := range entries {
			if strings.HasSuffix(entry.Model, latest) {
				return fmt.Errorf("%w: %s lists %s, an alias that can change under it; pin a dated model id",
					ErrInvalid, name, entry.ID())
			}
		}
	}
	return nil
}

// Load reads and parses a models file.
func Load(path string) (*Table, error) {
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
