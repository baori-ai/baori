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

// Tool is one connector tool as the build compiled it: where it comes from, read or write, its schemas and, for a
// write that addresses people, who it addresses and where its sender comes from. Name is the server's own name of an
// mcp tool, the one the guard calls.
type Tool struct {
	Connection  string            `json:"connection"`
	Source      string            `json:"source"`
	Access      string            `json:"access"`
	Name        string            `json:"name,omitempty"`
	Description string            `json:"description"`
	Input       json.RawMessage   `json:"input"`
	Output      json.RawMessage   `json:"output"`
	Hash        string            `json:"hash"`
	Method      string            `json:"method,omitempty"`
	Path        string            `json:"path,omitempty"`
	Request     *Request          `json:"request,omitempty"`
	Statement   *Statement        `json:"statement,omitempty"`
	Addresses   map[string]string `json:"addresses,omitempty"`
	Sender      *SentFrom         `json:"sender,omitempty"`
	// Says is where a write that sends a message to people takes its words, nil for any other tool.
	Says *Says `json:"says,omitempty"`
	// Pages says how a read tool gives a long list page by page; nil is one page.
	Pages *Pages `json:"pages,omitempty"`
}

// Says names the input fields of a message: the one that holds its words, the one that says how they are marked up and
// the ones that name its conversation when it addresses nobody by name.
type Says struct {
	Field  string   `json:"field"`
	Markup string   `json:"markup,omitempty"`
	Within []string `json:"within,omitempty"`
	// When says which of its writes reach a person outside; nil is every one.
	When *SaysWhen `json:"when,omitempty"`
}

// SaysWhen is the input field with a write's public or private switch and the value that sends it to the person.
type SaysWhen struct {
	Field  string `json:"field"`
	Equals any    `json:"equals"`
}

// Pages names the fields of a paged read tool (section 7, B11): the input field the bookmark is sent in, the output
// fields of the next bookmark, the items and an optional done bookmark, the item field holding the far side's record
// id, and the input field the page size is sent in.
type Pages struct {
	Bookmark string `json:"bookmark"`
	Next     string `json:"next"`
	Items    string `json:"items"`
	ID       string `json:"id,omitempty"`
	Done     string `json:"done,omitempty"`
	Size     string `json:"size,omitempty"`
}

// Statement is the one statement a tool of a postgres or mysql connection runs: its dialect, empty for postgres, its
// fixed SQL, its parameters bound in order as $1, $2 and on or as each ?, its row, byte and time limits, the time in
// milliseconds, and the type of each column it returns.
type Statement struct {
	Dialect  string            `json:"dialect,omitempty"`
	SQL      string            `json:"sql"`
	Params   []Param           `json:"params"`
	MaxRows  int               `json:"maxRows"`
	MaxBytes int64             `json:"maxBytes"`
	Timeout  int64             `json:"timeout"`
	Columns  map[string]string `json:"columns"`
}

// Param is one statement parameter: the input field it is read from and its Postgres type.
type Param struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// The places of an input field that is not in the body.
const (
	InPath  = "path"
	InQuery = "query"
)

// The ways a body is held in the input.
const (
	BodyFlat  = "flat"
	BodyWhole = "whole"
	BodyNone  = "none"
)

// The ways a body is sent other than JSON: as a form, or as the text of the whole body field as it is.
const (
	EncodingForm = "form"
	EncodingText = "text"
)

// Request is how the guard calls an openapi or package tool live, kept outside the tool hash: where each input field
// goes, how the body is held and sent, the idempotency mechanism, the answer that is a stated failure, or the one
// reason the tool cannot be called live.
type Request struct {
	In          map[string]string `json:"in,omitempty"`
	Body        string            `json:"body,omitempty"`
	Encoding    string            `json:"encoding,omitempty"`
	Idempotency *Idempotency      `json:"idempotency,omitempty"`
	Failed      *Failed           `json:"failed,omitempty"`
	Refused     string            `json:"refused,omitempty"`
	Compose     *Compose          `json:"compose,omitempty"`
	Server      string            `json:"server,omitempty"`
	Message     *Message          `json:"message,omitempty"`
	Allowed     *Allowed          `json:"allowed,omitempty"`
}

// Allowed is a connection's allow list: the only values the named input fields, joined by the separator, may hold.
type Allowed struct {
	Fields    []string `json:"fields"`
	Separator string   `json:"separator"`
	Values    []string `json:"values"`
}

// The kinds of a mail tool's message.
const (
	MessageCompose = "compose"
	MessageRead    = "read"
)

// Message is a mail tool whose message the guard writes from the structured input and sends base64url in Field, or
// reads from Field into its headers and plain text. Sender answers the signed-in account's own address.
type Message struct {
	Kind   string  `json:"kind"`
	Field  string  `json:"field"`
	Sender *Sender `json:"sender,omitempty"`
}

// Sender is the address that answers the signed-in account's own address in its field.
type Sender struct {
	Address string `json:"address"`
	Field   string `json:"field"`
}

// Compose is a query parameter the guard assembles from plain input fields: the fixed terms, the fixed first term
// when one is named, then each given field after its prefix, as its own term. Quoted sends the terms inside double
// quotes, as Microsoft Graph's $search takes them.
type Compose struct {
	Param  string            `json:"param"`
	Quoted bool              `json:"quoted,omitempty"`
	Fixed  []string          `json:"fixed,omitempty"`
	First  string            `json:"first,omitempty"`
	Terms  map[string]string `json:"terms"`
}

// Idempotency names where a write sends the operation id as the vendor's idempotency key, the only characters the
// field takes, and the status the vendor answers for a key used already.
type Idempotency struct {
	Header    string `json:"header,omitempty"`
	Field     string `json:"field,omitempty"`
	Alphabet  string `json:"alphabet,omitempty"`
	Duplicate int    `json:"duplicate,omitempty"`
}

// Failed names the answer that is a stated failure: its top-level field equal to a value, its reason in another.
type Failed struct {
	Field  string `json:"field"`
	Equals any    `json:"equals"`
	Reason string `json:"reason,omitempty"`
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
