package knowledge

import (
	"regexp"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Flag is one document that may hold personal data, by the kind of data found, never its value.
type Flag struct {
	Document string   `json:"document"`
	Kinds    []string `json:"kinds"`
}

// personalKinds are the shapes of personal data a sync looks for in a set not marked personal.
func personalKinds() []struct {
	kind    string
	pattern *regexp.Regexp
} {
	return []struct {
		kind    string
		pattern *regexp.Regexp
	}{
		{"an email address", regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)},
		{"a phone number", regexp.MustCompile(`\+?\d[\d ()-]{8,}\d`)},
		{"a bank account number", regexp.MustCompile(`\b[A-Z]{2}\d{2}[A-Z0-9 ]{10,30}\b`)},
	}
}

// personalIn names the kinds of personal data a text may hold, never the values.
func personalIn(text string) []string {
	var kinds []string
	for _, shape := range personalKinds() {
		if shape.pattern.MatchString(text) && !slices.Contains(kinds, shape.kind) {
			kinds = append(kinds, shape.kind)
		}
	}
	return kinds
}

// flag names a listed document with no heading, and one that holds data of a person.
func (d *Documents) flag(doc wire.Document) {
	text := strings.Builder{}
	for _, passage := range doc.Passages {
		text.WriteString(passage.Text + "\n")
	}
	if Unheaded(doc) {
		d.report.Unstructured = append(d.report.Unstructured, doc.Document)
	}
	if isPersonal(d.set) && d.set.PersonalEmbedding {
		d.report.Personal = append(d.report.Personal, Flag{Document: doc.Document, Kinds: []string{"a personal set"}})
		return
	}
	if kinds := personalIn(text.String()); len(kinds) > 0 && !isPersonal(d.set) {
		d.report.Personal = append(d.report.Personal, Flag{Document: doc.Document, Kinds: kinds})
	}
}
