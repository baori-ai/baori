package mailconfirm_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// @obligation AC-86
func TestGetNeverAnswers(t *testing.T) {
	r := newRig(t, nil)
	path := r.link(nil)
	for range 3 {
		expectText(t, r.get(path), http.StatusOK, mailconfirm.ConfirmText("Refund order 1042"))
	}
	r.expectCount(0)
	expectText(t, r.press(path, mailconfirm.ValueApprove), http.StatusOK,
		mailconfirm.SuccessText(store.ApprovalApproved, "Refund order 1042", runID))
	r.expectCount(1)
	got := r.desk.recorded[0]
	if got.Answer.Via != mailconfirm.Via || got.Identity.Name != annName || got.SignedIn != nil {
		t.Fatalf("the answer was recorded as %+v", got)
	}
	answered, _ := r.desk.Approval(approvalID)
	expectText(t, r.get(path), http.StatusOK, mailconfirm.AnsweredText(answered))
	r.expectCount(1)
}

// @obligation AC-87
func TestDoubleSubmitShowsExistingAnswer(t *testing.T) {
	r := newRig(t, nil)
	path, other := r.link(nil), r.link(func(l *mailconfirm.Link) { l.To, l.Person = "bob", "egret#bob" })
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() { r.press(path, mailconfirm.ValueReject) })
	}
	group.Wait()
	r.expectCount(1)
	answered, _ := r.desk.Approval(approvalID)
	want := "Already answered by ann on 21 November 2026 at 09:30 UTC. Answer: Rejected."
	if mailconfirm.AnsweredText(answered) != want {
		t.Fatalf("the answered sentence is %q", mailconfirm.AnsweredText(answered))
	}
	expectText(t, r.press(path, mailconfirm.ValueReject), http.StatusOK, want)
	expectText(t, r.press(other, mailconfirm.ValueApprove), http.StatusOK, want)
	r.expectCount(1)
}

// @obligation AC-90
func TestHighRiskGoesToFullPageChallenge(t *testing.T) {
	r := newRig(t, nil)
	path := r.high()
	full := r.press(path, mailconfirm.ValueApprove)
	expectText(t, full, http.StatusOK, mailconfirm.PasskeyText)
	expectText(t, full, http.StatusOK, "Approve: Refund order 1042, run run-7.")
	r.expectCount(0)
	challenge := between(full.body, `name="challenge" value="`, `"`)
	if challenge == "" || !strings.Contains(full.body, "/console/step-up?challenge="+challenge) {
		t.Fatalf("the full page carries no challenge: %s", full.body)
	}
	redeem := func(id string) page {
		return r.redeem(path, mailconfirm.ValueApprove, id)
	}
	expectText(t, redeem(challenge), http.StatusForbidden, mailconfirm.WrongText)
	r.expectCount(0)
	if err := r.gate.Hold(context.Background(), challenge, "held"); err != nil {
		t.Fatal(err)
	}
	expectText(t, redeem(challenge), http.StatusOK, mailconfirm.SuccessText("approved", "Refund order 1042", runID))
	r.expectCount(1)
	signed := r.desk.recorded[0].SignedIn
	if signed == nil || signed.Name() != annPerson || !signed.AuthTime.Equal(begin()) {
		t.Fatalf("the high-risk answer was recorded without its fresh confirmation: %+v", signed)
	}
	answered, _ := r.desk.Approval(approvalID)
	expectText(t, redeem(challenge), http.StatusOK, mailconfirm.AnsweredText(answered))
	r.expectCount(1)
}

// @obligation AC-92
func TestLinkExpiry(t *testing.T) {
	r := newRig(t, nil)
	path := r.link(nil)
	r.clock.move(24 * time.Hour)
	expectText(t, r.get(path), http.StatusGone, mailconfirm.ExpiredText)
	expectText(t, r.press(path, mailconfirm.ValueApprove), http.StatusGone, mailconfirm.ExpiredText)
	r.expectCount(0)
	fresh := newRig(t, nil)
	fresh.desk.approvals[approvalID] = store.Approval{
		ID: approvalID, RunID: runID, Status: store.ApprovalPending, ExpiresAt: begin().Add(time.Minute),
	}
	early := fresh.link(nil)
	fresh.clock.move(time.Minute)
	expectText(t, fresh.press(early, mailconfirm.ValueApprove), http.StatusGone, mailconfirm.ExpiredText)
	fresh.expectCount(0)
}

// @obligation AC-108
func TestScannerAndPreviewRecordNothing(t *testing.T) {
	r := newRig(t, nil)
	path := r.link(nil)
	for _, agent := range []string{"Microsoft Office Protocol Discovery", "Slackbot-LinkExpanding 1.0", "Mimecast"} {
		head := r.do(http.MethodHead, path, nil, map[string]string{"User-Agent": agent})
		if head.status != http.StatusOK || head.body != "" {
			t.Fatalf("HEAD gave %d %q", head.status, head.body)
		}
		checkOnlyButtons(t, r.do(http.MethodGet, path, nil, map[string]string{"User-Agent": agent}))
	}
	r.expectCount(0)
}

func between(text, from, to string) string {
	_, after, found := strings.Cut(text, from)
	if !found {
		return ""
	}
	value, _, _ := strings.Cut(after, to)
	return value
}

// checkOnlyButtons says a page offers exactly the two explicit buttons, runs nothing by itself, and sends the headers
// that keep the token out of caches and referrers.
func checkOnlyButtons(t *testing.T, shown page) {
	t.Helper()
	if strings.Count(shown.body, `type="submit"`) != 2 || !strings.Contains(shown.body, `value="approve">Approve<`) ||
		!strings.Contains(shown.body, `value="reject">Reject<`) || strings.Contains(shown.body, "<script") ||
		strings.Contains(shown.body, "http-equiv") {
		t.Fatalf("the page offers more than two explicit buttons: %s", shown.body)
	}
	if shown.header.Get("Referrer-Policy") != "no-referrer" || shown.header.Get("Cache-Control") != "no-store" ||
		!strings.Contains(shown.header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("the page headers are %v", shown.header)
	}
}

// @obligation AC-1202
func TestAC1202ValuesChangedAfterTheLinkWasSealedSendThePersonToTheConsole(t *testing.T) {
	r := newRig(t, nil)
	path := r.link(nil)
	r.desk.mu.Lock()
	moved := r.desk.approvals[approvalID]
	moved.Revision = 2
	r.desk.approvals[approvalID] = moved
	r.desk.mu.Unlock()
	expectText(t, r.get(path), http.StatusConflict, mailconfirm.ChangedText)
	expectText(t, r.press(path, mailconfirm.ValueApprove), http.StatusConflict, mailconfirm.ChangedText)
	r.expectCount(0)
	if !strings.Contains(mailconfirm.ChangedText, "Open the approval in the console") {
		t.Fatalf("the sentence %q does not send the person to the console", mailconfirm.ChangedText)
	}
	raced := newRig(t, nil)
	raced.desk.refuse = fmt.Errorf("answering: %w", store.ErrStaleRevision)
	expectText(t, raced.press(raced.link(nil), mailconfirm.ValueApprove), http.StatusConflict, mailconfirm.ChangedText)
}

// @obligation AC-1202
func TestAC1202AnAnswerRefusedForAnotherReasonIsLogged(t *testing.T) {
	var logged bytes.Buffer
	r := newRig(t, func(o *mailconfirm.Options) { o.Logger = slog.New(slog.NewTextHandler(&logged, nil)) })
	r.desk.refuse = errors.New("the store is not answering")
	path := r.link(nil)
	expectText(t, r.press(path, mailconfirm.ValueApprove), http.StatusGone, mailconfirm.UsedText)
	line := logged.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, "could not record an answer") ||
		!strings.Contains(line, "approval="+approvalID) || !strings.Contains(line, "the store is not answering") {
		t.Fatalf("logged %q, want one line naming the approval and the error", line)
	}
	if strings.Contains(line, strings.TrimPrefix(path, mailconfirm.Prefix)) {
		t.Fatalf("the log line carries the link token: %q", line)
	}
}
