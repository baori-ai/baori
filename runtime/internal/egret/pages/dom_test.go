package pages

import (
	"encoding/json"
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
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is not installed; the page script tests run with node")
	}
	out, err := exec.CommandContext(t.Context(), node, filepath.Join("testdata", "dom.mjs"), //nolint:gosec // fixed files
		filepath.Join("static", script), scenario).Output()
	if err != nil {
		t.Fatalf("running %s in %s: %v %s", script, scenario, err, out)
	}
	var run domRun
	if err := json.Unmarshal(out, &run); err != nil {
		t.Fatalf("reading %s: %v", out, err)
	}
	return run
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
