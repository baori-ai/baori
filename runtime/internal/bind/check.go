package bind

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrChanged means the input is not the one that was approved.
var ErrChanged = errors.New("the input is not the one that was approved")

// Apply gives the input a person approved: what was proposed, with their changes laid over it.
func Apply(proposed, change map[string]any) map[string]any {
	final := maps.Clone(proposed)
	if final == nil {
		final = map[string]any{}
	}
	maps.Copy(final, change)
	return final
}

// Check compares the input about to be sent with the approved one and names every field that differs. The approved
// input already holds the approver's changes, so a field may only differ from what was proposed by the approved value.
func Check(approved map[string]any, input any) error {
	mapped, ok := input.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: the input is not an object", ErrChanged)
	}
	return compare(approved, mapped, slices.Collect(maps.Keys(Apply(approved, mapped))))
}

// CheckCarried compares a fallback's input with the approved one, for the fields the approved input has. The fallback
// is another tool and may need a field the approved write does not have, so a field of its own is not compared.
func CheckCarried(approved map[string]any, input any) error {
	mapped, ok := input.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: the input is not an object", ErrChanged)
	}
	return compare(approved, mapped, slices.Collect(maps.Keys(approved)))
}

func compare(approved, mapped map[string]any, names []string) error {
	slices.Sort(names)
	differing := []string{}
	for _, name := range names {
		same, err := equal(approved[name], mapped[name])
		if err != nil {
			return err
		}
		if !same {
			differing = append(differing, name)
		}
	}
	if len(differing) > 0 {
		return fmt.Errorf("%w: %s changed", ErrChanged, strings.Join(differing, ", "))
	}
	return nil
}

func equal(left, right any) (bool, error) {
	a, err := canonicalJSON(left)
	if err != nil {
		return false, err
	}
	b, err := canonicalJSON(right)
	if err != nil {
		return false, err
	}
	return bytes.Equal(a, b), nil
}
