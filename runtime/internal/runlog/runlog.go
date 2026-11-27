// Package runlog keeps the server run log (FR-22, FR-23): one log per run with each step's name, code, trace and, in
// the test environment only, the service answer trimmed to 2 KiB. Every entry is cleaned on the server before it is
// written: secrets are withheld by value and by field name in every environment, a service answer is kept only when
// the environment is test, and production keeps metadata only. Each run and each environment have a size cap, and a
// sweep off the request path deletes runs older than 7 days.
//
// The guard writes the log through Writer, fed by Recorder from the event hub. The connector reads it through the
// signed run-log read, NewReadHandler, which answers the run-log contract with every service answer marked as outside
// text.
package runlog

import (
	"regexp"
	"strings"
	"time"
)

// The caps of NFR-3: answer text per step, steps per run, bytes per run and bytes per environment, and the age after
// which a run is deleted.
const (
	MaxAnswer   = 2048
	MaxSteps    = 200
	MaxRunBytes = 1 << 20
	MaxEnvBytes = 50 << 20
	MaxAge      = 7 * 24 * time.Hour
)

// TestEnvironment is the one environment whose service answers are kept. The run-log contract allows an answer only
// there.
const TestEnvironment = "test"

// Withheld is the mark a secret's value or a secret field is replaced by.
const Withheld = "[secret withheld]"

// withheldName is the mark a secret is replaced by inside a step name or a code, whose patterns allow no space.
const withheldName = "withheld"

// emptyTrace is the trace id of a step that carried none, so the entry still reads as the contract asks.
const emptyTrace = "00000000000000000000000000000000"

// codeOK is the code of a step that finished without a refusal or an error.
const codeOK = "ok"

// The patterns and limits of run-log.json.
var (
	envPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	tracePattern  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	cursorPattern = regexp.MustCompile(`^[0-9]{19}_[A-Za-z0-9_-]{1,64}$`)
)

const (
	maxStepName = 128
	maxCode     = 64
	maxRunID    = 64
)

// Step is one step as the guard saw it, before cleaning: its name, its code (empty is ok), its W3C trace id, when it
// was recorded and the service answer, any JSON value or text.
type Step struct {
	Step    string
	Code    string
	TraceID string
	At      time.Time
	Answer  any
}

// entry is one cleaned step as the store writes it.
type entry struct {
	Step    string
	Code    string
	TraceID string
	At      time.Time
	Answer  string
}

// safeRunID gives a run id the contract and a file name accept: any other character becomes an underscore, cut at 64.
func safeRunID(runID string) string {
	return truncate(keepOnly(runID, isIDRune, '_'), maxRunID)
}

func isIDRune(r rune) bool {
	return r == '_' || r == '-' || isAlnum(r)
}

func isAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// keepOnly replaces each rune the test refuses by the replacement.
func keepOnly(text string, keep func(rune) bool, replacement rune) string {
	return strings.Map(func(r rune) rune {
		if keep(r) {
			return r
		}
		return replacement
	}, text)
}

// truncate cuts ASCII text at n bytes.
func truncate(text string, n int) string {
	if len(text) > n {
		return text[:n]
	}
	return text
}
