package pages

import (
	"encoding/json"
	"maps"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// domRun is what the stand-in DOM saw a page script do.
type domRun struct {
	Closed  bool   `json:"closed"`
	Focused string `json:"focused"`
	Role    string `json:"role"`
	Posts   []struct {
		To      string         `json:"to"`
		Message map[string]any `json:"message"`
		Target  string         `json:"target"`
	} `json:"posts"`
	Fetches []struct {
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
	} `json:"fetches"`
	Status       string `json:"status"`
	Answer       string `json:"answer"`
	AnswerHidden bool   `json:"answerHidden"`
}

// runScript runs a script of pages/static in a scenario of testdata/dom.mjs with node, which the repository needs.
func runScript(t *testing.T, script, scenario string) domRun {
	t.Helper()
	var run domRun
	readRun(t, script, scenario, &run)
	return run
}

// readRun runs a script in a scenario and decodes what the stand-in DOM printed.
func readRun(t *testing.T, script, scenario string, run any) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is not installed; the page script tests run with node")
	}
	out, err := exec.CommandContext(t.Context(), node, filepath.Join("testdata", "dom.mjs"), //nolint:gosec // fixed files
		filepath.Join("static", script), scenario).Output()
	if err != nil {
		t.Fatalf("running %s in %s: %v %s", script, scenario, err, out)
	}
	if err := json.Unmarshal(out, run); err != nil {
		t.Fatalf("reading %s: %v", out, err)
	}
}

// @obligation EF-10
// @obligation AC-14
// TestEF10AConfirmationWindowClosesOrSaysDone proves a confirmed page closes a window a script opened, and in a window
// the browser keeps the done sentence is the role=status element that takes the focus.
func TestEF10AConfirmationWindowClosesOrSaysDone(t *testing.T) {
	opened := runScript(t, DoneScript, "done-opened")
	failIf(t, !opened.Closed, "got %+v, want a window a script opened closed", opened)
	alone := runScript(t, DoneScript, "done-alone")
	failIf(t, alone.Closed || alone.Focused != "done" || alone.Role != "status",
		"got %+v, want the done sentence kept with role=status and the focus", alone)
}

// @obligation EF-11
// @obligation AC-17
// @obligation AC-18
// TestEF11TheNamesPageWorksFramedWithNoOpener proves the names page framed by Egret with window.opener null tells the
// parent baori-view-ready first, takes the link only from the pinned origin and from the parent, sends it only in the
// header, draws the names inside the page and posts only codes, each at the exact origin and never "*".
func TestEF11TheNamesPageWorksFramedWithNoOpener(t *testing.T) {
	run := runScript(t, "view.js", "view-framed")
	failIf(t, len(run.Posts) < 3 || run.Posts[0].Message["type"] != "baori-view-ready",
		"got %+v, want baori-view-ready first", run.Posts)
	received := 0
	for _, post := range run.Posts {
		raw, _ := json.Marshal(post.Message)
		failIf(t, post.To != "egret" || post.Target != "https://egret.example",
			"got a message to %s at %q, want the parent at the exact origin", post.To, post.Target)
		failIf(t, strings.Contains(string(raw), "Ada") || strings.Contains(string(raw), "Grace"),
			"got a name in a message to the embedding page: %s", raw)
		if post.Message["type"] == "baori-view-received" {
			received++
		}
	}
	failIf(t, received != 1, "got %d links taken, want only the one from the pinned origin and the parent", received)
	last := run.Posts[len(run.Posts)-1].Message
	failIf(t, last["type"] != "baori-view-done" || last["result"] != "shown", "got %v, want shown last", last)
	failIf(t, run.AnswerHidden || !strings.Contains(run.Answer, "Ada Lovelace"), "got %+v, want the names drawn here",
		run)
	failIf(t, len(run.Fetches) != 2 || run.Fetches[1].Headers["Baori-View-Link"] == "" ||
		strings.Contains(run.Fetches[1].Path, "?"), "got %+v, want the link in the header alone", run.Fetches)
}

// @obligation EF-11
// @obligation AC-17
// TestEF11TheNamesPageTakesTheOpenerAsAFullPageAndRefusesWithNeither proves a names page opened in a window answers
// the window that opened it, and a page with neither a parent nor an opener says to open it from Egret and posts
// nothing.
func TestEF11TheNamesPageTakesTheOpenerAsAFullPageAndRefusesWithNeither(t *testing.T) {
	opened := runScript(t, "view.js", "view-opened")
	failIf(t, len(opened.Posts) == 0 || opened.Posts[0].To != "egret" ||
		opened.Posts[0].Message["type"] != "baori-view-ready" || !strings.Contains(opened.Answer, "Grace Hopper"),
		"got %+v, want the opener answered", opened)
	alone := runScript(t, "view.js", "view-alone")
	failIf(t, len(alone.Posts) != 0 || alone.Status != "Open this from Egret." || alone.Focused != "status",
		"got %+v, want the opened-without-egret refusal and no message", alone)
}

// The words of the passkey script.
const (
	cancelWords = "Passkey cancelled. Nothing changed. Try again when you are ready."
	enrolCancel = "No passkey was added. It was cancelled, or this browser or device cannot keep one. Nothing changed. " +
		"Try again, or use another browser or device."
	waitWords    = "Waiting for your passkey."
	serverWords  = "The server did not answer. Nothing changed. Try again."
	browserWords = "This browser could not use a passkey here. Nothing changed. Try another browser or device."
	codeSentence = "Ask for a new enrol code on the server; this one is used or older than 10 minutes."
)

// The server of a try that refuses the challenge.
const refusing = "refused"

// try is what the server and the browser do on one try of a passkey form, and how long the page then waits.
type try struct {
	Server   string `json:"server"`
	Code     string `json:"code,omitempty"`
	Sentence string `json:"sentence,omitempty"`
	Browser  string `json:"browser,omitempty"`
	Wait     int    `json:"wait,omitempty"`
}

// stand is how the form stands at one moment.
type stand struct {
	Status      string `json:"status"`
	Refused     bool   `json:"refused"`
	Enabled     bool   `json:"enabled"`
	Label       string `json:"label"`
	Invalid     string `json:"invalid"`
	DescribedBy string `json:"describedBy"`
	Focused     string `json:"focused"`
}

// passkeyRun is what the passkey script did: what it asked the server, what it asked the browser and how the form
// stood while each try waited and after it.
type passkeyRun struct {
	Asks  []map[string]string `json:"asks"`
	Calls []struct {
		Call    string `json:"call"`
		Options struct {
			PublicKey struct {
				Selection map[string]any `json:"authenticatorSelection"`
			} `json:"publicKey"`
		} `json:"options"`
	} `json:"calls"`
	Tries []struct {
		Waiting stand `json:"waiting"`
		After   stand `json:"after"`
		Calls   int   `json:"calls"`
		Sent    int   `json:"sent"`
	} `json:"tries"`
}

// runPasskey runs the passkey script on a form of a kind, enrol or assert, through the tries.
func runPasskey(t *testing.T, kind string, tries ...try) passkeyRun {
	t.Helper()
	scenario, err := json.Marshal(map[string]any{"kind": kind, "tries": tries})
	failIf(t, err != nil, "encoding the scenario: %v", err)
	var run passkeyRun
	readRun(t, "passkey.js", string(scenario), &run)
	failIf(t, len(run.Tries) != len(tries), "got %d tries, want %d", len(run.Tries), len(tries))
	return run
}

// failed is how a form stands after a failure that is not the field's fault.
func failed(words string, refused bool) stand {
	return stand{
		Status: words, Refused: refused, Enabled: true, Label: "Add passkey", DescribedBy: "code-hint", Focused: "button",
	}
}

// TestFR1TheScriptAsksForAPasskeyThatCanBeFound proves create asks for a discoverable passkey with user verification.
func TestFR1TheScriptAsksForAPasskeyThatCanBeFound(t *testing.T) {
	run := runPasskey(t, "enrol", try{Server: "ok"})
	failIf(t, len(run.Calls) != 1 || run.Calls[0].Call != "create" || run.Tries[0].Sent != 1,
		"got %+v, want one create and the form sent", run)
	want := map[string]any{"residentKey": "required", "requireResidentKey": true, "userVerification": "required"}
	failIf(t, !maps.Equal(run.Calls[0].Options.PublicKey.Selection, want), "got %v, want %v",
		run.Calls[0].Options.PublicKey.Selection, want)
}

// TestAC6TheScriptSendsTheCodeForEnrolAlone proves an enrol form sends its code with the purpose enrol, a confirm form
// sends none, and a refusal never reaches create.
func TestAC6TheScriptSendsTheCodeForEnrolAlone(t *testing.T) {
	enrol := runPasskey(t, "enrol", try{Server: refusing, Code: "passkey-enrol-code", Sentence: codeSentence})
	want := map[string]string{"purpose": "enrol", "binding": "", "code": "THE-CODE"}
	failIf(t, !maps.Equal(enrol.Asks[0], want), "got %v, want %v", enrol.Asks[0], want)
	failIf(t, len(enrol.Calls) != 0 || enrol.Tries[0].Sent != 0, "got %+v, want nothing made after a refusal", enrol)
	confirm := runPasskey(t, "assert", try{Server: "ok"})
	want = map[string]string{"purpose": "go-live", "binding": "sha256:aa"}
	failIf(t, !maps.Equal(confirm.Asks[0], want), "got %v, want %v", confirm.Asks[0], want)
	failIf(t, len(confirm.Calls) != 1 || confirm.Calls[0].Call != "get" || confirm.Tries[0].Sent != 1,
		"got %+v, want one get and the form sent", confirm)
}

// TestAC7EachFailureOfTheScriptHasItsOwnWords proves every failure before a valid challenge is the server's, a wait of
// 10 seconds too, and after it a cancel and another browser error each have their words. The button comes back, a late
// answer changes nothing and the next try starts clear.
func TestAC7EachFailureOfTheScriptHasItsOwnWords(t *testing.T) {
	const wait = 10000
	for name, c := range map[string]struct {
		try     try
		words   string
		refused bool
		calls   int
	}{
		"a refusal":                {try{Server: refusing, Code: "too-many-uploads", Sentence: "Wait."}, "Wait.", true, 0},
		"a refusal with no words":  {try{Server: refusing}, serverWords, true, 0},
		"a page of a front":        {try{Server: "page"}, serverWords, true, 0},
		"an answer with no fields": {try{Server: "empty"}, serverWords, true, 0},
		"a request that fails":     {try{Server: "down"}, serverWords, true, 0},
		"a request never settling": {try{Server: "silent", Wait: wait}, serverWords, true, 0},
		"a body never settling":    {try{Server: "cut", Wait: wait}, serverWords, true, 0},
		"an answer that is late":   {try{Server: "late", Wait: wait}, serverWords, true, 0},
		"a cancel":                 {try{Server: "ok", Browser: "NotAllowedError"}, enrolCancel, false, 1},
		"an abort":                 {try{Server: "ok", Browser: "AbortError"}, enrolCancel, false, 1},
		"another browser error":    {try{Server: "ok", Browser: "NotSupportedError"}, browserWords, true, 1},
	} {
		t.Run(name, func(t *testing.T) {
			run := runPasskey(t, "enrol", c.try, try{Server: "ok"})
			first, next := run.Tries[0], run.Tries[1]
			failIf(t, first.After != failed(c.words, c.refused), "got %+v, want %+v", first.After, failed(c.words, c.refused))
			failIf(t, first.Calls != c.calls || first.Sent != 0, "got %+v, want nothing sent", first)
			waiting := stand{Status: waitWords, Label: "Confirming", DescribedBy: "code-hint"}
			failIf(t, next.Waiting != waiting || next.Sent != 1, "got %+v, want the next try clear and sent", next)
		})
	}
	early := runPasskey(t, "enrol", try{Server: "silent", Wait: wait - 1}).Tries[0].After
	failIf(t, early.Enabled || early.Status != waitWords, "got %+v before 10 seconds, want the wait", early)
}

// TestAC8OnlyARefusedCodeMarksTheField proves a refused code marks the field, ties it to the sentence and focuses it,
// any other refusal leaves it unmarked with the focus on the button, and the next try takes the mark back.
func TestAC8OnlyARefusedCodeMarksTheField(t *testing.T) {
	code := try{Server: refusing, Code: "passkey-enrol-code", Sentence: codeSentence}
	other := try{Server: refusing, Code: "passkey-registered", Sentence: "You already have a passkey."}
	run := runPasskey(t, "enrol", code, other)
	marked := stand{
		Status: codeSentence, Refused: true, Enabled: true, Label: "Add passkey", Invalid: "true",
		DescribedBy: "code-hint passkey-status", Focused: "field",
	}
	failIf(t, run.Tries[0].After != marked, "got %+v, want %+v", run.Tries[0].After, marked)
	failIf(t, run.Tries[1].Waiting.Invalid != "" || run.Tries[1].Waiting.Refused, "got %+v, want the next try clear",
		run.Tries[1].Waiting)
	unmarked := failed("You already have a passkey.", true)
	failIf(t, run.Tries[1].After != unmarked, "got %+v, want %+v", run.Tries[1].After, unmarked)
}

// TestAC15ACancelledConfirmationSaysHowToGetAPasskey proves the cancel words of a confirm form go on with how to get an
// enrol code, and on the enrol form the same error names a cancel, a device that cannot keep a passkey and the next
// step, with no refusal look and the focus on the button.
func TestAC15ACancelledConfirmationSaysHowToGetAPasskey(t *testing.T) {
	cancel := try{Server: "ok", Browser: "NotAllowedError"}
	want := cancelWords + " No passkey for this server on this device? Ask the server owner for an enrol code to add one."
	confirm := runPasskey(t, "assert", cancel).Tries[0].After
	failIf(t, confirm.Status != want || confirm.Focused != "button", "got %+v, want %q", confirm, want)
	enrol := runPasskey(t, "enrol", cancel).Tries[0].After
	failIf(t, enrol != failed(enrolCancel, false), "got %+v, want %+v", enrol, failed(enrolCancel, false))
}
