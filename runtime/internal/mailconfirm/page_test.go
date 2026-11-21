package mailconfirm_test

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// pagesDir holds every state as rendered, the pages the WebKit screenshot test in packages/view opens.
const pagesDir = "testdata/pages"

// statePages renders each state of the page through the handler, the way a person reaches it.
func statePages(t *testing.T) map[string]page {
	t.Helper()
	pages := map[string]page{}
	r := newRig(t, nil)
	path := r.link(nil)
	pages[mailconfirm.StateConfirm] = r.get(path)
	pages[mailconfirm.StatePasskey] = r.press(r.high(), mailconfirm.ValueApprove)
	pages[mailconfirm.StateSuccess] = r.press(path, mailconfirm.ValueApprove)
	pages[mailconfirm.StateAnswered] = r.get(path)
	two := newRig(t, nil)
	two.desk.approvals[approvalID] = store.Approval{ID: approvalID, RunID: runID, Status: store.ApprovalPending, Count: 2}
	twice := two.link(nil)
	two.press(twice, mailconfirm.ValueApprove)
	pages[mailconfirm.StateUsed] = two.get(twice)
	late := newRig(t, nil)
	lateLink := late.link(nil)
	late.clock.move(25 * time.Hour)
	pages[mailconfirm.StateExpired] = late.get(lateLink)
	other := newRig(t, func(o *mailconfirm.Options) {
		o.Session = func(*http.Request) (string, bool) { return "egret#mallory", true }
	})
	pages[mailconfirm.StateWrong] = other.get(other.link(nil))
	return pages
}

// @obligation AC-88
func TestStateCopy(t *testing.T) {
	pages := statePages(t)
	answered := "Already answered by ann on 21 November 2026 at 09:30 UTC. Answer: Approved."
	for state, want := range map[string]string{
		mailconfirm.StateConfirm:  "<h1>Approve or reject: Refund order 1042</h1>",
		mailconfirm.StateAnswered: "<h1>" + answered + "</h1>",
		mailconfirm.StateExpired:  "<h1>This approval has expired. Nothing was approved.</h1>",
		mailconfirm.StateUsed: "<h1>This link has already been used. Open the approval in the console to see its " +
			"answer.</h1>",
		mailconfirm.StateWrong: "<h1>This link was sent to someone else. Sign in as the person it was sent to.</h1>",
		mailconfirm.StatePasskey: "<h1>This approval needs a fresh confirmation. Open this page in Safari or your " +
			"browser to confirm with your passkey.</h1>",
		mailconfirm.StateSuccess: "<h1>Done. You approved Refund order 1042 for run run-7.</h1>",
	} {
		got := pages[state]
		if !strings.Contains(got.body, want) || !strings.Contains(got.body, `data-state="`+state+`"`) {
			t.Errorf("the %s state reads %s, want %s", state, got.body, want)
		}
	}
	confirm := pages[mailconfirm.StateConfirm].body
	if !strings.Contains(confirm, `value="approve">Approve</button>`) ||
		!strings.Contains(confirm, `value="reject">Reject</button>`) {
		t.Errorf("the confirm state lacks its two buttons: %s", confirm)
	}
	checkPages(t, pages)
}

var (
	tokenText     = regexp.MustCompile(`/approve/[A-Za-z0-9_-]{40,}`)
	challengeText = regexp.MustCompile(`challenge(=|" value=")[0-9a-f]{16,}`)
)

// stable writes a page with its sealed token and challenge id replaced, so the kept copy does not change per run.
func stable(body string) string {
	body = tokenText.ReplaceAllString(body, "/approve/TOKEN")
	return challengeText.ReplaceAllString(body, "challenge${1}CHALLENGE")
}

// checkPages compares each state with the copy kept for the screenshot test, and writes them again when
// BAORI_WRITE_PAGES is set.
func checkPages(t *testing.T, pages map[string]page) {
	t.Helper()
	for state, got := range pages {
		file := filepath.Join(pagesDir, state+".golden")
		if os.Getenv("BAORI_WRITE_PAGES") != "" {
			if err := os.WriteFile(file, []byte(stable(got.body)), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		kept, err := os.ReadFile(file) //nolint:gosec // a file of this package's testdata
		if err != nil || string(kept) != stable(got.body) {
			t.Errorf("%s differs from the rendered %s state: run with BAORI_WRITE_PAGES=1", file, state)
		}
	}
}
