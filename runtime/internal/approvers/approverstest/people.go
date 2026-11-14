// Package approverstest gives tests a directory of approvers that needs no file.
package approverstest

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/approvers"
)

// People maps each name to the roles it holds. A name it does not hold names nobody.
type People map[string][]string

// Person finds the identity of a typed name.
func (p People) Person(name string) (approvers.Identity, bool, error) {
	roles, ok := p[name]
	if !ok {
		return approvers.Identity{}, false, nil
	}
	return approvers.Identity{Name: name, Roles: slices.Clone(roles)}, true, nil
}

// Shop is the people the tests answer as, each holding every role the tests' approvals name. Anyone else is ineligible
// for a role slot.
func Shop() People {
	every := []string{"lead", "support-lead", "finance"}
	people := People{}
	for _, name := range []string{
		"sara", "sara@acme.example", "maya", "a", "ann", "b", "bo", "boss", "chief", "omar", "olu", "s", "lead", "finance",
	} {
		people[name] = every
	}
	return people
}
