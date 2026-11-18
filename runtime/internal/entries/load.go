package entries

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// A byte copy of packages/contract/schema/entries.json, because go:embed cannot reach outside this module. A test
// holds the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../packages/contract/schema/entries.json entries.schema.json
//go:embed entries.schema.json
var contractSchema []byte

// ErrInvalid marks an entries file the guard will not route from.
var ErrInvalid = errors.New("the entries file cannot be routed from")

// Parse checks an entries document against the contract and decodes it.
func Parse(data []byte) (*Table, error) {
	compiled, err := schema.Compile("", contractSchema)
	if err != nil {
		return nil, fmt.Errorf("%w: the guard's entries schema does not compile: %w", ErrInvalid, err)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("%w: it is not valid JSON: %w", ErrInvalid, err)
	}
	if problems := compiled.Validate(value); len(problems) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, problems[0].Named())
	}
	var table Table
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&table); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := signedWebhooks(table); err != nil {
		return nil, err
	}
	if err := oneSigner(table); err != nil {
		return nil, err
	}
	if err := compileShapes(&table); err != nil {
		return nil, err
	}
	return &table, nil
}

// signedWebhooks refuses a webhook route with no signing, which the contract schema no longer rules out alone: the
// guard never routes a delivery it has no way to verify.
func signedWebhooks(table Table) error {
	for _, route := range table.Routes {
		if route.Kind == KindWebhook && route.Signing == nil {
			return fmt.Errorf("%w: the webhook route %s has no signing, so its deliveries cannot be verified. "+
				"Declare it with entry.webhook(source, Agent).signedWith(connection) and build again",
				ErrInvalid, route.Address)
		}
	}
	return nil
}

// Source is the entries file and the table the guard routes from now. It starts empty, so nothing is routed until a
// good file is read: every failure leaves fewer ways in, never more.
type Source struct {
	path    string
	current atomic.Pointer[Table]
	watch   atomic.Pointer[func(*Table)]
}

// NewSource returns a source over a file, routing nothing yet.
func NewSource(path string) *Source {
	s := &Source{path: path}
	s.current.Store(&Table{})
	return s
}

// Read reads and checks the file without changing what is routed. A source with no file reads the empty table.
func (s *Source) Read() (*Table, error) {
	if s.path == "" {
		return &Table{}, nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s, run baori build first: %w", ErrInvalid, s.path, err)
	}
	table, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	return table, nil
}

// Set routes from a table, then tells the watcher of the table it swapped in.
func (s *Source) Set(table *Table) {
	s.current.Store(table)
	if watch := s.watch.Load(); watch != nil {
		(*watch)(table)
	}
}

// Watch sets the one function Set calls after each swap, as the guard re-arms its route wakes on every reload.
func (s *Source) Watch(watch func(*Table)) {
	s.watch.Store(&watch)
}

// Table is what is routed now.
func (s *Source) Table() *Table {
	return s.current.Load()
}
