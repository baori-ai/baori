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

// Check compares the input about to be sent with the approved one and names every field that differs. The approved
// input already holds the approver's changes, so a field may only differ from what was proposed by the approved value.
// A key counts as well as its value: an added or dropped null is another input, with another digest. A difference
// inside an object is named by its full dotted path, such as message.toRecipients.
func Check(approved map[string]any, input any) error {
	mapped, ok := input.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: the input is not an object", ErrChanged)
	}
	return compare(approved, mapped, keysOf(approved, mapped), true)
}

// CheckCarried compares a fallback's input with the approved one, for the fields the approved input has. The fallback
// is another tool and may need a field the approved write does not have, so a field of its own is not compared, null
// included. The fallback has a shape of its own, so there an approved null and a field left out are the same value.
func CheckCarried(approved map[string]any, input any) error {
	mapped, ok := input.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: the input is not an object", ErrChanged)
	}
	return compare(approved, mapped, slices.Collect(maps.Keys(approved)), false)
}

func compare(approved, mapped map[string]any, names []string, keysCount bool) error {
	differing, err := differences("", approved, mapped, names, keysCount)
	if err != nil {
		return err
	}
	if len(differing) == 0 {
		return nil
	}
	tops, leaves := []string{}, []string{}
	for _, path := range differing {
		top, _, _ := strings.Cut(path, pathSeparator)
		if !slices.Contains(tops, top) {
			tops = append(tops, top)
		}
		if path != top {
			leaves = append(leaves, path)
		}
	}
	reason := fmt.Errorf("%w: %s changed", ErrChanged, strings.Join(tops, ", "))
	if len(leaves) > 0 {
		reason = fmt.Errorf("%w (%s)", reason, strings.Join(leaves, ", "))
	}
	return reason
}

// differences names each differing field under the prefix. Where both sides of a key are objects and keys count, it
// names the differing fields inside, so the reason points at the leaf; a carried check compares the object whole.
func differences(prefix string, approved, mapped map[string]any, names []string, keysCount bool) ([]string, error) {
	slices.Sort(names)
	differing := []string{}
	for _, name := range names {
		same, err := equal(approved[name], mapped[name])
		if err != nil {
			return nil, err
		}
		if same && (!keysCount || hasKey(approved, name) == hasKey(mapped, name)) {
			continue
		}
		inner, err := inside(prefix+name, approved[name], mapped[name], keysCount)
		if err != nil {
			return nil, err
		}
		differing = append(differing, inner...)
	}
	return differing, nil
}

// inside names the differing fields within one differing field: its leaves when both sides are objects and keys
// count, and the field itself otherwise.
func inside(path string, left, right any, keysCount bool) ([]string, error) {
	leftObject, isLeft := left.(map[string]any)
	rightObject, isRight := right.(map[string]any)
	if !keysCount || !isLeft || !isRight {
		return []string{path}, nil
	}
	inner, err := differences(path+pathSeparator, leftObject, rightObject, keysOf(leftObject, rightObject), keysCount)
	if err != nil || len(inner) > 0 {
		return inner, err
	}
	return []string{path}, nil
}

func keysOf(left, right map[string]any) []string {
	union := maps.Clone(left)
	if union == nil {
		union = map[string]any{}
	}
	maps.Copy(union, right)
	return slices.Collect(maps.Keys(union))
}

func hasKey(object map[string]any, name string) bool {
	_, found := object[name]
	return found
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
