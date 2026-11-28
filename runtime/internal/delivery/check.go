package delivery

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// reservedPrefix starts every secret name the guard keeps for itself, which no delivery may sign with.
const reservedPrefix = "BAORI_"

// ErrDeclaration marks a delivery declaration the guard will not start with.
var ErrDeclaration = errors.New("a delivery declaration is refused")

// Check refuses, at guard start, a declaration whose secret name is reserved (BAORI_*), shared with another address
// or not set in the guard environment. It names addresses and secret names, never a value.
func Check(table *entries.Table, secrets func(name string) (string, bool)) error {
	if table == nil {
		return nil
	}
	names := make([]string, 0, len(table.Deliveries))
	for name := range table.Deliveries {
		names = append(names, name)
	}
	slices.Sort(names)
	owner := map[string]string{}
	var problems []error
	for _, name := range names {
		secret := table.Deliveries[name].Secret
		switch value, set := secrets(secret); {
		case strings.HasPrefix(secret, reservedPrefix):
			problems = append(problems, fmt.Errorf("%w: the address %s uses the reserved secret name %s; "+
				"name a secret that does not start with BAORI_", ErrDeclaration, name, secret))
		case owner[secret] != "":
			problems = append(problems, fmt.Errorf("%w: the addresses %s and %s share the secret name %s; "+
				"give each address its own secret", ErrDeclaration, owner[secret], name, secret))
		case !set || value == "":
			problems = append(problems, fmt.Errorf("%w: the secret %s of the address %s is not set; "+
				"set it in the guard environment", ErrDeclaration, secret, name))
		}
		owner[secret] = name
	}
	return errors.Join(problems...)
}
