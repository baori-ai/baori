package connections

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// A byte copy of packages/contract/schema/tools.json, because go:embed cannot reach outside this module. A test holds
// the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../packages/contract/schema/tools.json tools.schema.json
//go:embed tools.schema.json
var toolsSchema []byte

// ToolsFormat is the tools format version this guard reads.
const ToolsFormat = 1

// The sources of a connector tool.
const (
	SourceMCP     = "mcp"
	SourceOpenAPI = "openapi"
	SourcePackage = "package"
)

// ErrToolsInvalid marks a tools file the guard will not read.
var ErrToolsInvalid = errors.New("the tools file cannot be read")

// Tool is one connector tool as the build compiled it: where it comes from, read or write, and its schemas. Name is
// the server's own name of an mcp tool, the one the guard calls.
type Tool struct {
	Connection  string          `json:"connection"`
	Source      string          `json:"source"`
	Access      string          `json:"access"`
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description"`
	Input       json.RawMessage `json:"input"`
	Output      json.RawMessage `json:"output"`
	Hash        string          `json:"hash"`
	Method      string          `json:"method,omitempty"`
	Path        string          `json:"path,omitempty"`
}

// Tools is every connector tool of the project by its grant name, <connection>/<tool>. The empty table holds no
// tool, so no connector tool runs live.
type Tools struct {
	Format int             `json:"format"`
	Tools  map[string]Tool `json:"tools"`
}

// Find gives one tool by its grant name. A nil table holds nothing.
func (t *Tools) Find(name string) (Tool, bool) {
	if t == nil {
		return Tool{}, false
	}
	found, ok := t.Tools[name]
	return found, ok
}

// ParseTools checks the format version first, then the document against the contract, and decodes it.
func ParseTools(data []byte) (*Tools, error) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("%w: it is not valid JSON: %w", ErrToolsInvalid, err)
	}
	document, _ := value.(map[string]any)
	format, stated := document["format"].(float64)
	if !stated {
		return nil, fmt.Errorf("%w: it states no format, run baori build again", ErrToolsInvalid)
	}
	if format != ToolsFormat {
		return nil, fmt.Errorf("%w: it is format %v and this guard reads format %d, "+
			"so build with the baori that matches this guard", ErrToolsInvalid, format, ToolsFormat)
	}
	compiled, err := schema.Compile("", toolsSchema, plan.ContractSchema())
	if err != nil {
		return nil, fmt.Errorf("%w: the guard's tools schema does not compile: %w", ErrToolsInvalid, err)
	}
	if problems := compiled.Validate(value); len(problems) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrToolsInvalid, problems[0].Named())
	}
	var table Tools
	if err := json.Unmarshal(data, &table); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrToolsInvalid, err)
	}
	return &table, nil
}

// LoadTools reads and parses a tools file. An empty path and a file that does not exist are the empty table: a
// project with no connector tool writes no tools file.
func LoadTools(path string) (*Tools, error) {
	empty := &Tools{Format: ToolsFormat, Tools: map[string]Tool{}}
	if path == "" {
		return empty, nil
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s, run baori build again: %w", ErrToolsInvalid, path, err)
	}
	table, err := ParseTools(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return table, nil
}
