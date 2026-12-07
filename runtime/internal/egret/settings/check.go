package settings

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// Problem is one thing the writer checks of a config version refuse: a stable code, where, and a sentence that says
// the fix. The codes are those of packages/contract/src/settings/documents.ts.
type Problem struct {
	Code    string
	Path    string
	Message string
}

// The problem codes of checkConfigVersion.
const (
	ProblemShape          = "settings-shape"
	ProblemKeyUnknown     = "settings-key-unknown"
	ProblemTypeMismatch   = "settings-type-mismatch"
	ProblemValueMissing   = "settings-value-missing"
	ProblemTarget         = "settings-target"
	ProblemDuplicate      = "settings-duplicate"
	ProblemAddress        = "settings-address"
	ProblemSecret         = "settings-secret"
	ProblemSequence       = "config-sequence"
	ProblemPreviousFirst  = "config-previous-at-first"
	ProblemPreviousNeeded = "config-previous-missing"
	ProblemPreviousDigest = "config-previous-digest"
	ProblemMadeFor        = "config-made-for"
	ProblemComputedField  = "config-computed-field"
	pathPrevious          = "/previous"
)

var (
	digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	addressLike   = regexp.MustCompile(`(?i)@|[a-z][a-z0-9+.-]*://|^www\.|\+\d[\d\s().-]{6,}\d|` +
		`(^|\D)\d{3}[\s.-]\d{3,4}[\s.-]\d{3,4}(\D|$)`)
	tokenLike = regexp.MustCompile(`sk-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|xox[abp]-[A-Za-z0-9-]{10,}|` +
		`\b(AKIA|ASIA)[0-9A-Z]{16}\b|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.|[0-9a-fA-F]{32,}`)
	encodedRun    = regexp.MustCompile(`[A-Za-z0-9+/_]{32,}`)
	hasDigit      = regexp.MustCompile(`[0-9]`)
	hasLetter     = regexp.MustCompile(`[A-Za-z]`)
	secretField   = regexp.MustCompile(`(?i)secret|password|token|api_?key|credential`)
	personField   = regexp.MustCompile(`(?i)^(email|phone|person|people|user|address)`)
	computedField = regexp.MustCompile(`^(class|change_class|fits?|confirmed|owner_confirmed)$`)
)

// fixes are the second sentences of an address or target problem, by the type or target they are about.
var fixes = map[string]string{ //nolint:gochecknoglobals // fixed sentences
	"roles":     "Name a role, such as finance-lead, instead; the permission snapshot says who holds it.",
	"route":     "Write role:<role> or channel:<driver> instead, such as channel:slack.",
	"channel":   "Name a notification driver, such as email or slack, instead.",
	"bare-host": "Write the bare host name, such as api.shopify.com, with no scheme, port or path.",
	"person":    "Remove it; a settings document names roles and channels only, never a person.",
	"agent":     "is set for the whole agent. Remove its target.",
	"step":      "is set for one step. Add the step it is for as its target.",
	"host":      "is set for one host. Add the candidate host it is for as its target.",
}

func fixFor(kind string) string {
	if fix, ok := fixes[kind]; ok {
		return fix
	}
	return fixes["person"]
}

func encoded(text string) bool {
	for _, run := range encodedRun.FindAllString(text, -1) {
		if hasDigit.MatchString(run) && hasLetter.MatchString(run) {
			return true
		}
	}
	return false
}

func textProblems(text, path, kind string) []Problem {
	if addressLike.MatchString(text) {
		return []Problem{{ProblemAddress, path, path + " holds an address, a phone number or a person. " + fixFor(kind)}}
	}
	if tokenLike.MatchString(text) || encoded(text) {
		return []Problem{secretProblem(path)}
	}
	return nil
}

func secretProblem(path string) Problem {
	return Problem{ProblemSecret, path, path + " holds a secret. Remove it; secrets are set on the runtime only."}
}

// fieldProblems refuses a computed field, a field named like a secret and a field named like a person.
func fieldProblems(raw map[string]any, at string) []Problem {
	var found []Problem
	for _, field := range slices.Sorted(mapKeys(raw)) {
		path := at + "/" + field
		switch {
		case computedField.MatchString(field):
			found = append(found, Problem{ProblemComputedField, path, "Remove " + field + "; class, fit and " +
				"confirmation are computed by code."})
		case secretField.MatchString(field):
			found = append(found, secretProblem(path))
		case personField.MatchString(field):
			found = append(found, Problem{ProblemAddress, path, path + " holds an address, a phone number or a " +
				"person. " + fixes["person"]})
		}
	}
	return found
}

func mapKeys(raw map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for key := range raw {
			if !yield(key) {
				return
			}
		}
	}
}

// texts are the text of an entry the people and secret checks read: its target, then its value or each item of it.
func texts(entry map[string]any, at string) [][3]string {
	var out [][3]string
	if target, ok := entry["target"].(string); ok {
		out = append(out, [3]string{target, at + "/target", "bare-host"})
	}
	kind, _ := entry["type"].(string)
	if list, ok := entry["value"].([]any); ok {
		for i, item := range list {
			if text, ok := item.(string); ok {
				out = append(out, [3]string{text, at + "/value/" + strconv.Itoa(i), kind})
			}
		}
		return out
	}
	if text, ok := entry["value"].(string); ok {
		out = append(out, [3]string{text, at + "/value", kind})
	}
	return out
}

func entryProblems(entry any, at string, seen map[string]bool) []Problem {
	raw, ok := entry.(map[string]any)
	if !ok {
		return nil
	}
	found := fieldProblems(raw, at)
	for _, text := range texts(raw, at) {
		found = append(found, textProblems(text[0], text[1], text[2])...)
	}
	key := textOf(raw["key"])
	if _, has := raw["value"]; !has {
		found = append(found, Problem{ProblemValueMissing, at + "/value", key + " has no value. Give it a value in " +
			"the shape its type names."})
	}
	row, ok := DeclarationOf(key)
	if !ok {
		return append(found, Problem{ProblemKeyUnknown, at + "/key", key + " is not in the settings table. Use a " +
			"key the table declares."})
	}
	if kind := textOf(raw["type"]); kind != row.Type {
		found = append(found, Problem{ProblemTypeMismatch, at + "/type", row.Key + " is a " + row.Type + " setting, " +
			"not " + kind + ". Write type " + row.Type + " with such a value."})
	}
	target, hasTarget := raw["target"]
	if (row.Target == targetAgent) == hasTarget {
		found = append(found, Problem{ProblemTarget, at + "/target", row.Key + " " + fixes[row.Target]})
	}
	name := row.Key
	if text, ok := target.(string); ok {
		name = row.Key + " for " + text
	}
	if seen[name] {
		found = append(found, Problem{ProblemDuplicate, at, name + " is set twice. Keep one value for each key and " +
			"target."})
	}
	seen[name] = true
	return found
}

// textOf is a decoded value as JavaScript's String() writes it, for the sentences.
func textOf(value any) string {
	switch v := value.(type) {
	case nil:
		return "undefined"
	case string:
		return v
	case json.Number:
		return v.String()
	}
	raw, _ := json.Marshal(value)
	return string(raw)
}

func sequenceProblems(raw map[string]any) []Problem {
	number, isNumber := raw["sequence"].(json.Number)
	sequence, err := number.Float64()
	_, hasPrevious := raw["previous"]
	switch {
	case !isNumber || err != nil || sequence != math.Trunc(sequence) || sequence < 1:
		return []Problem{{ProblemSequence, "/sequence", "sequence is " + textOf(raw["sequence"]) + ". Start at 1 " +
			"and add one for each new config version."}}
	case sequence == 1 && hasPrevious:
		return []Problem{{ProblemPreviousFirst, pathPrevious, "The first config version has no previous one. Remove " +
			"previous."}}
	case sequence > 1 && !hasPrevious:
		return []Problem{{ProblemPreviousNeeded, pathPrevious, "sequence " + number.String() + " needs previous. Add " +
			"the digest of the previous version."}}
	}
	return nil
}

func isDigest(value any) bool {
	text, ok := value.(string)
	return ok && digestPattern.MatchString(text)
}

// rules are what a schema cannot say about a config version, in the order checkConfigVersion finds them.
func rules(raw map[string]any) []Problem {
	found := fieldProblems(raw, "")
	if !isDigest(raw["made_for"]) {
		found = append(found, Problem{ProblemMadeFor, "/made_for", "Write made_for as sha256:<hex> of the signed " +
			"release, never its label."})
	}
	found = append(found, sequenceProblems(raw)...)
	if previous, has := raw["previous"]; has && !isDigest(previous) {
		found = append(found, Problem{ProblemPreviousDigest, pathPrevious, "Write previous as sha256:<hex> over the " +
			"previous signed payload."})
	}
	list, _ := raw["values"].([]any)
	seen := map[string]bool{}
	for i, entry := range list {
		found = append(found, entryProblems(entry, "/values/"+strconv.Itoa(i), seen)...)
	}
	return found
}

// CheckConfigVersion runs the writer checks of a config version on the exact signed payload bytes, as
// checkConfigVersion of @baori/contract does: first the people, secret, table and chain rules, then the
// config-version.json writer schema, then a strict decode. verifyConfigVersion only reads, so the road runs this
// again on every verified payload. It gives the version, or every problem found with the first one leading.
func CheckConfigVersion(payload []byte) (contract.ConfigVersion, []Problem) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return contract.ConfigVersion{}, []Problem{shapeProblem("", "is not JSON")}
	}
	if raw, ok := value.(map[string]any); ok {
		if found := rules(raw); len(found) > 0 {
			return contract.ConfigVersion{}, found
		}
	}
	if err := checked("config-version", "", payload); err != nil {
		return contract.ConfigVersion{}, []Problem{shapeProblem("", "does not match the schema")}
	}
	var version contract.ConfigVersion
	strict := json.NewDecoder(bytes.NewReader(payload))
	strict.DisallowUnknownFields()
	if strict.Decode(&version) != nil {
		return contract.ConfigVersion{}, []Problem{shapeProblem("", "does not read")}
	}
	return version, nil
}

func shapeProblem(path, what string) Problem {
	return Problem{ProblemShape, path, "The value at " + strings.TrimSpace(path+" "+what) + ". Change it to match " +
		"config-version.json."}
}
