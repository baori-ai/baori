package chain

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The TS side the FR-5 codes are mirrored in: the code list of the laptop with the files it imports, and the error
// catalog.
const (
	tsCodesFile = "../../../../packages/baori/src/errors/codes.ts"
	catalogFile = "../../../../docs/modules/framework/error-catalog.md"
)

// importPattern finds a relative import of a TS file.
var importPattern = regexp.MustCompile(`from '(\.{1,2}/[^']+)\.js'`)

// keyOrPerson finds what a sentence must never hold: a digest or key id, an address, or a person id.
var keyOrPerson = regexp.MustCompile(`sha256:|[0-9a-f]{16,}|@|\b0[0-9A-HJKMNP-TV-Z]{25}\b`)

// readTSCodes reads codes.ts and every TS file it imports, following imports, into one text.
func readTSCodes(t *testing.T) string {
	t.Helper()
	seen := map[string]bool{}
	var text strings.Builder
	var read func(name string)
	read = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		raw, err := os.ReadFile(name) //nolint:gosec // a fixed source file of this repository
		if err != nil {
			return
		}
		text.Write(raw)
		for _, match := range importPattern.FindAllStringSubmatch(string(raw), -1) {
			read(filepath.Join(filepath.Dir(name), match[1]+".ts"))
		}
	}
	read(tsCodesFile)
	failIf(t, text.Len() == 0, "got no %s to read", tsCodesFile)
	return text.String()
}

// @obligation AC-37 EF-02
// TestAC37EF02EveryFR5CodeHasASentenceNamingNoKeyOrPerson proves each FR-5 code is unique, has its own sentence that
// ends with a period, holds no em dash, no digest, key id, address or person id, and is no other code's sentence.
func TestAC37EF02EveryFR5CodeHasASentenceNamingNoKeyOrPerson(t *testing.T) {
	codes := FR5Codes()
	failIf(t, len(codes) != 19, "got %d FR-5 codes, want the 19 frozen ones", len(codes))
	failIf(t, len(slices.Compact(slices.Sorted(slices.Values(codes)))) != len(codes), "got a code listed twice")
	fallback := Sentence("no-such-code")
	for _, code := range codes {
		sentence := Sentence(code)
		failIf(t, sentence == fallback, "got %s with no sentence", code)
		failIf(t, !strings.HasSuffix(sentence, ".") || strings.Contains(sentence, "\u2014"),
			"got %q for %s, want a plain sentence ending with a period", sentence, code)
		failIf(t, keyOrPerson.MatchString(sentence), "got %q for %s naming a key or person", sentence, code)
		failIf(t, slices.Contains(ServerCodes(), code), "got %s in the frozen FR-11 server codes too", code)
	}
	failIf(t, len(fr5Sentences()) != len(codes), "got %d FR-5 sentences, want one per code", len(fr5Sentences()))
}

// @obligation AC-37 EF-02
// TestAC37EF02EveryFR5CodeHasATSCodeAndACatalogRow proves each FR-5 code is quoted in codes.ts or a file it imports
// and has a row in the error catalog. It waits while the TS side holds none of them yet (W0T lands after W0G); once
// one is mirrored every one must be.
func TestAC37EF02EveryFR5CodeHasATSCodeAndACatalogRow(t *testing.T) {
	ts := readTSCodes(t)
	catalog, err := os.ReadFile(catalogFile)
	failIf(t, err != nil, "reading %s: %v", catalogFile, err)
	mirrored := slices.ContainsFunc(FR5Codes(), func(code string) bool { return strings.Contains(ts, "'"+code+"'") })
	if !mirrored {
		t.Skip("codes.ts mirrors no FR-5 code yet; W0T adds them")
	}
	for _, code := range FR5Codes() {
		failIf(t, !strings.Contains(ts, "'"+code+"'"), "got %s with no TS code in codes.ts", code)
		failIf(t, !strings.Contains(string(catalog), "`"+code+"`"), "got %s with no error catalog row", code)
	}
}
