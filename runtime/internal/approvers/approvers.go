// Package approvers reads .baori/approvers.json, the owner's mapping of a channel's user id to an approver identity,
// and judges which approval slot an identity may answer. A user id is matched exactly; nothing is ever inferred from a
// display name or an email. The file is read on each lookup, so a removed entry stops answering at once.
package approvers

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// Format is the approvers format version this guard reads.
const Format = 1

// A byte copy of packages/contract/schema/approvers.json, because go:embed cannot reach outside this module.
//
//go:generate cp ../../../packages/contract/schema/approvers.json approvers.schema.json
//go:embed approvers.schema.json
var contractSchema []byte

// ErrInvalid marks an approvers file the guard will not map anyone from; then every press is unmapped.
var ErrInvalid = errors.New("the approvers file cannot be read")

// Identity is who a channel user maps to: the name an approval slot names, and the roles held besides it.
type Identity struct {
	Name  string
	Roles []string
}

// Person is one entry of the file.
type Person struct {
	Roles    []string          `json:"roles"`
	Channels map[string]string `json:"channels"`
}

// Directory is the whole file.
type Directory struct {
	Format int               `json:"format"`
	People map[string]Person `json:"people"`
}

// Parse checks a file against the contract's schema and reads it.
func Parse(data []byte) (Directory, error) {
	checked, err := schema.Compile("", contractSchema)
	if err != nil {
		return Directory{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return Directory{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if problems := checked.Validate(value); len(problems) > 0 {
		return Directory{}, fmt.Errorf("%w: %s %s", ErrInvalid, problems[0].Pointer, problems[0].Message)
	}
	var directory Directory
	if err := json.Unmarshal(data, &directory); err != nil {
		return Directory{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return directory, nil
}

// Lookup finds the identity whose user id in a connection is exactly the one given.
func (d Directory) Lookup(connection, user string) (Identity, bool) {
	for _, name := range slices.Sorted(maps.Keys(d.People)) {
		person := d.People[name]
		if id, ok := person.Channels[connection]; ok && id == user && user != "" {
			return Identity{Name: name, Roles: slices.Clone(person.Roles)}, true
		}
	}
	return Identity{}, false
}

// File is the approvers file on disk, read again on each lookup. An empty path maps nobody.
type File struct {
	Path string
}

// Lookup reads the file and finds the identity of a channel user. A missing file maps nobody; an unreadable one maps
// nobody and says why.
func (f File) Lookup(connection, user string) (Identity, bool, error) {
	if f.Path == "" {
		return Identity{}, false, nil
	}
	data, err := os.ReadFile(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return Identity{}, false, nil
	}
	if err != nil {
		return Identity{}, false, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	directory, err := Parse(data)
	if err != nil {
		return Identity{}, false, err
	}
	who, found := directory.Lookup(connection, user)
	return who, found, nil
}
