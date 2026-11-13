package knowledge

import (
	"errors"
	"fmt"
	"slices"
)

// DefaultClass is a set's data class when the class states none (6.7).
const DefaultClass = "internal"

// ErrLooser marks a source or document whose data class is looser than the class above it.
var ErrLooser = errors.New("a knowledge data class is looser than the one above it")

func strictness() []string {
	return []string{"public", "internal", "personal", "secret"}
}

// Placement is where a document sits: its set's class, its source's and its own, each empty when not stated.
type Placement struct {
	Set      string
	Source   string
	Document string
	Name     string
}

// ClassOf is the class a document's passages end up with (6.7): the set's, then a stricter one of its source, then a
// stricter one of the document. A looser one is refused with a sentence.
func ClassOf(at Placement) (string, error) {
	class := at.Set
	if class == "" {
		class = DefaultClass
	}
	for _, step := range []struct{ given, what string }{{at.Source, "its source"}, {at.Document, "the document"}} {
		if step.given == "" {
			continue
		}
		if !slices.Contains(strictness(), step.given) {
			return "", fmt.Errorf("%w: %s gives %s the data class %q, which is not public, internal, personal or "+
				"secret", ErrLooser, step.what, at.Name, step.given)
		}
		if slices.Index(strictness(), step.given) < slices.Index(strictness(), class) {
			return "", fmt.Errorf("%w: %s marks %s %s, looser than %s above it; a source or document may be "+
				"stricter than its set, never looser", ErrLooser, step.what, at.Name, step.given, class)
		}
		class = step.given
	}
	return class, nil
}
