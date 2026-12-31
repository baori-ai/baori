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

// Identity is who a channel user maps to: the name an approval slot names, the roles held besides it, and whether the
// owner marked the person as an operator.
type Identity struct {
	Name     string
	Roles    []string
	Operator bool
	// PersonalData is the owner's mark that lets the person show, erase and correct a subject's records.
	PersonalData bool
}

// Person is one entry of the file. Operator is the owner's mark that gives a signed-in console session operator
// rights; only the guard reads it, never a token claim or the browser.
type Person struct {
	Roles    []string          `json:"roles"`
	Channels map[string]string `json:"channels"`
	// Emails holds, per mail connection, where the person's approval emails go. Nobody is ever looked up by it.
	Emails   map[string]string `json:"emails,omitempty"`
	Users    map[string]string `json:"users,omitempty"`
	Operator bool              `json:"operator,omitempty"`
	// PersonalData is the owner's mark for a subject's records; Operator never implies it.
	PersonalData bool `json:"personalData,omitempty"`
}

// identityOf is the identity a person of the file gives under its name.
func identityOf(name string, person Person) Identity {
	return Identity{
		Name: name, Roles: slices.Clone(person.Roles), Operator: person.Operator, PersonalData: person.PersonalData,
	}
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

// LookupUser finds the identity whose subject at an issuer is exactly the one given: issuer plus subject, as a
// channel user id is matched, never an email.
func (d Directory) LookupUser(issuer, subject string) (Identity, bool) {
	for _, name := range slices.Sorted(maps.Keys(d.People)) {
		person := d.People[name]
		if id, ok := person.Users[issuer]; ok && id == subject && subject != "" {
			return identityOf(name, person), true
		}
	}
	return Identity{}, false
}

// Person finds the identity the file names exactly, with its roles.
func (d Directory) Person(name string) (Identity, bool) {
	person, ok := d.People[name]
	if !ok || name == "" {
		return Identity{}, false
	}
	return Identity{Name: name, Roles: slices.Clone(person.Roles)}, true
}

// Holding gives each person who holds a role, by name, with their user id on each channel connection and
// their address on each mail connection.
func (d Directory) Holding(role string) map[string]map[string]string {
	found := map[string]map[string]string{}
	for name, person := range d.People {
		if slices.Contains(person.Roles, role) {
			found[name] = map[string]string{}
			maps.Copy(found[name], person.Channels)
			maps.Copy(found[name], person.Emails)
		}
	}
	return found
}

// Mailbox is where one person's approval emails go, and the signed-in person they confirm a high-risk answer as: their
// subject at the one issuer the file gives them, empty when it gives none or several.
type Mailbox struct {
	Address string
	Person  string
}

// Mailboxes gives who a slot of an approval stands for, by name, each with their mailbox on a mail connection: the
// person of that name, or everyone holding that role. A person with no address there is left out.
func (d Directory) Mailboxes(slot, connection string) map[string]Mailbox {
	found := map[string]Mailbox{}
	for name, person := range d.People {
		address := person.Emails[connection]
		if address == "" || slot == "" || (name != slot && !slices.Contains(person.Roles, slot)) {
			continue
		}
		box := Mailbox{Address: address}
		for issuer, subject := range person.Users {
			if len(person.Users) == 1 {
				box.Person = issuer + "#" + subject
			}
		}
		found[name] = box
	}
	return found
}

// File is the approvers file on disk, read again on each lookup. An empty path maps nobody.
type File struct {
	Path string
}

// Lookup reads the file and finds the identity of a channel user. A missing file maps nobody; an unreadable one maps
// nobody and says why.
func (f File) Lookup(connection, user string) (Identity, bool, error) {
	directory, err := f.read()
	who, found := directory.Lookup(connection, user)
	return who, found, err
}

// LookupUser reads the file and finds the identity of a signed-in person by issuer and subject.
func (f File) LookupUser(issuer, subject string) (Identity, bool, error) {
	directory, err := f.read()
	who, found := directory.LookupUser(issuer, subject)
	return who, found, err
}

// Person reads the file and finds the identity a console answer's typed name names. A missing file names nobody.
func (f File) Person(name string) (Identity, bool, error) {
	directory, err := f.read()
	who, found := directory.Person(name)
	return who, found, err
}

// Holding reads the file and gives each person who holds a role with their channel user ids.
func (f File) Holding(role string) (map[string]map[string]string, error) {
	directory, err := f.read()
	return directory.Holding(role), err
}

// Mailboxes reads the file and gives who a slot stands for with their mailbox on a mail connection.
func (f File) Mailboxes(slot, connection string) (map[string]Mailbox, error) {
	directory, err := f.read()
	return directory.Mailboxes(slot, connection), err
}

func (f File) read() (Directory, error) {
	if f.Path == "" {
		return Directory{}, nil
	}
	data, err := os.ReadFile(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return Directory{}, nil
	}
	if err != nil {
		return Directory{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return Parse(data)
}
