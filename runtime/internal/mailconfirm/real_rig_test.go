package mailconfirm_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// confirmPlan is one approval and nothing else: the run waits on it at its first revision.
const confirmPlan = `{"plan":1,"agent":"confirm","version":"1.0.0","input":{},"steps":[` +
	`{"id":"approval","kind":"approval","approvers":["support-lead"]}]}`

// realRig is the confirm page mounted on the guard's own API server, over the real engine and the memory store with
// the store's approval rules, holding one run that waits on an approval. Links are sealed by the real mailer.
type realRig struct {
	t        *testing.T
	store    store.Store
	engine   *engine.Engine
	links    *mailconfirm.Links
	url      string
	runID    string
	approval store.Approval
}

func newRealRig(t *testing.T) *realRig {
	t.Helper()
	links, err := mailconfirm.NewLinks([]byte(strings.Repeat("r", mailconfirm.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	held, hub, logger := memory.New(), events.NewHub(), slog.New(slog.DiscardHandler)
	e := engine.New(engine.Options{
		Store: held, Worker: workertest.New(), Hub: hub, Logger: logger, Approvers: approverstest.Shop(),
	})
	t.Cleanup(e.Close)
	p, err := plan.Decode(strings.NewReader(confirmPlan))
	if err != nil {
		t.Fatal(err)
	}
	runID, err := e.Start(engine.StartRequest{Plan: p, Input: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	pending, err := held.PendingApprovals()
	if err != nil || len(pending) != 1 {
		t.Fatalf("got %v %v, want one approval", pending, err)
	}
	api := server.New(server.Options{Engine: e, Store: held, Hub: hub, Logger: logger})
	api.Mount(mailconfirm.Prefix, mailconfirm.New(mailconfirm.Options{
		Links: links, Spent: mailconfirm.NewMemorySpent(wallClock{}), Approvals: held, Answers: e,
		People: approverstest.Shop(), Clock: wallClock{}, Logger: logger,
	}))
	web := httptest.NewServer(api.Handler())
	t.Cleanup(web.Close)
	return &realRig{t: t, store: held, engine: e, links: links, url: web.URL, runID: runID, approval: pending[0]}
}

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

// mailed is the link the real mailer puts in the email it sends to sara for the approval as the store holds it now.
func (r *realRig) mailed() string {
	r.t.Helper()
	now, err := r.store.Approval(r.approval.ID)
	if err != nil {
		r.t.Fatal(err)
	}
	box := &inbox{}
	mailer := outbox.Mailer{Links: r.links, Sender: box, Now: time.Now, Runtime: r.url}
	if err := mailer.Send(context.Background(), outbox.ApprovalMail{
		Approval: now, Agent: "confirm", Title: "Refund order 1042", To: []outbox.Addressee{{Name: "sara"}},
	}); err != nil {
		r.t.Fatal(err)
	}
	start := strings.Index(box.body, r.url+mailconfirm.Prefix)
	if start < 0 {
		r.t.Fatalf("the email holds no link: %s", box.body)
	}
	link, _, _ := strings.Cut(box.body[start:], "\n")
	return strings.TrimSpace(link)
}

type inbox struct{ body string }

func (b *inbox) Send(_ context.Context, _, _, body string) error {
	b.body = body
	return nil
}

// press posts the Approve button of a link as a browser does, with no session and no Origin.
func (r *realRig) press(link string) page {
	r.t.Helper()
	form := url.Values{fieldDecision: {mailconfirm.ValueApprove}}.Encode()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, link, strings.NewReader(form))
	if err != nil {
		r.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	return page{status: response.StatusCode, body: string(body), header: response.Header}
}

// answered counts the run's approval.answered events, each with the channel it says the answer came through.
func (r *realRig) answered() []string {
	r.t.Helper()
	r.engine.Wait()
	found, err := r.store.Events(r.runID, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	via := []string{}
	for _, event := range found {
		if event.Name == events.NameApprovalAnswered {
			said, _ := event.Value["via"].(string)
			via = append(via, said)
		}
	}
	return via
}

// @obligation AC-1201
func TestAC1201AnAnswerFromTheEmailPageIsRecordedOnTheRealEngineAndStore(t *testing.T) {
	r := newRealRig(t)
	if r.approval.Revision != 1 {
		t.Fatalf("the approval is at revision %d, want 1", r.approval.Revision)
	}
	link := r.mailed()
	first := r.press(link)
	expectText(t, first, http.StatusOK, "Done. You approved Refund order 1042 for run "+r.runID+".")
	if via := r.answered(); len(via) != 1 || via[0] != mailconfirm.Via {
		t.Fatalf("the run has answers through %v, want one through email", via)
	}
	run, _, err := r.store.LoadRun(r.runID)
	if err != nil || run.Status == store.RunWaiting {
		t.Fatalf("the run is %q (%v), want it to have left waiting", run.Status, err)
	}
	expectText(t, r.press(link), http.StatusOK, "Already answered by sara")
	if via := r.answered(); len(via) != 1 {
		t.Fatalf("a second press recorded %d answers, want still 1", len(via))
	}
}
