package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

// maxShown is how many characters of a value a problem names. The value comes from an unchecked file.
const maxShown = 120

// quoted gives a value for a sentence: strings in quotes, everything else as its JSON, cut to length with control
// characters escaped.
func quoted(value any) string {
	if text, ok := value.(string); ok {
		return `"` + printable(text) + `"`
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "a value that cannot be shown"
	}
	return printable(strings.TrimSpace(out.String()))
}

func quotedList(list []any) string {
	names := make([]string, 0, len(list))
	for _, item := range list {
		names = append(names, quoted(item))
	}
	return strings.Join(names, ", ")
}

// printable cuts text to length and escapes what would change how a sentence reads on a terminal or in a log.
func printable(text string) string {
	var out strings.Builder
	count := 0
	for _, char := range text {
		if count == maxShown {
			out.WriteString("...")
			break
		}
		count++
		out.WriteString(shownRune(char))
	}
	return out.String()
}

func shownRune(char rune) string {
	if unicode.IsControl(char) || unicode.In(char, unicode.Cf, unicode.Zl, unicode.Zp) {
		return fmt.Sprintf(`\u%04x`, char)
	}
	return string(char)
}

// childPath names a field under a path. The field's name comes from the file too.
func childPath(at, name string) string {
	return at + "/" + printable(name)
}
