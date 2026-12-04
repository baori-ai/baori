package mailconfirm_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// The approval, approver and form fields every test names.
const (
	approvalID     = "apr-1"
	annName        = "ann"
	annPerson      = "egret#ann"
	fieldDecision  = "decision"
	fieldChallenge = "challenge"
	runID          = "run-7"
)

// begin is when every test starts.
func begin() time.Time { return time.Date(2026, 11, 21, 9, 30, 0, 0, time.UTC) }

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Sleep(context.Context, time.Duration) error { return nil }

func (c *clock) move(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(by)
}

// desk is the store and the engine in one: it keeps approvals and takes answers once, at the approval's revision, as
// the store's compare-and-set does, counting every answer it recorded.
type desk struct {
	mu        sync.Mutex
	approvals map[string]store.Approval
	recorded  []answering.Verified
	refuse    error
}

func (d *desk) Approval(id string) (store.Approval, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	approval, found := d.approvals[id]
	if !found {
		return store.Approval{}, store.ErrNotFound
	}
	return approval, nil
}

func (d *desk) AnswerVerified(id string, verified answering.Verified) (store.Approval, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.refuse != nil {
		return store.Approval{}, d.refuse
	}
	approval := d.approvals[id]
	if approval.Status != store.ApprovalPending {
		return store.Approval{}, store.ErrAlreadyAnswered
	}
	if verified.Answer.Revision != approval.Revision {
		return store.Approval{}, store.ErrStaleRevision
	}
	answer := verified.Answer
	answer.By, answer.At = verified.Identity.Name, begin()
	approval.Answers = append(approval.Answers, answer)
	if len(approval.Answers) >= approval.Count {
		approval.Status = answer.Decision
	}
	d.approvals[id] = approval
	d.recorded = append(d.recorded, verified)
	return approval, nil
}

func (d *desk) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.recorded)
}

type verifier struct{}

func (verifier) VerifyConfirmation(_ context.Context, _ string, want stepup.Expected) (stepup.Signed, error) {
	return stepup.Signed{Person: want.Person, AuthTime: want.Now, AMR: []string{stepup.MethodPasskey}}, nil
}

type rig struct {
	t       *testing.T
	clock   *clock
	desk    *desk
	links   *mailconfirm.Links
	gate    *stepup.Gate
	options mailconfirm.Options
	handler *mailconfirm.Handler
}

func newRig(t *testing.T, change func(*mailconfirm.Options)) *rig {
	t.Helper()
	links, err := mailconfirm.NewLinks([]byte(strings.Repeat("k", mailconfirm.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{now: begin()}
	d := &desk{approvals: map[string]store.Approval{
		approvalID: {
			ID: approvalID, RunID: runID, Status: store.ApprovalPending, Count: 1, Digest: "sha256:ab",
			Revision: 1,
		},
	}}
	gate := stepup.New(stepup.Config{}, stepup.NewMemoryStore(), c, verifier{})
	options := mailconfirm.Options{
		Links: links, Spent: mailconfirm.NewMemorySpent(c), Approvals: d, Answers: d, Gate: gate, Clock: c,
	}
	if change != nil {
		change(&options)
	}
	return &rig{
		t: t, clock: c, desk: d, links: links, gate: gate, options: options, handler: mailconfirm.New(options),
	}
}

// link seals a link to the approval at the revision the desk holds it at now, as the mailer does when it sends.
func (r *rig) link(change func(*mailconfirm.Link)) string {
	r.t.Helper()
	held, _ := r.desk.Approval(approvalID)
	link := mailconfirm.Link{
		Approval: approvalID, Run: runID, To: annName, Person: annPerson, Title: "Refund order 1042",
		Revision: held.Revision, Expires: begin().Add(24 * time.Hour),
	}
	if change != nil {
		change(&link)
	}
	token, err := r.links.Seal(link)
	if err != nil {
		r.t.Fatal(err)
	}
	return mailconfirm.Prefix + token
}

type page struct {
	status int
	body   string
	header http.Header
}

func (r *rig) do(method, path string, form url.Values, header map[string]string) page {
	r.t.Helper()
	var body *strings.Reader
	if form == nil {
		body = strings.NewReader("")
	} else {
		body = strings.NewReader(form.Encode())
	}
	request := httptest.NewRequestWithContext(context.Background(), method, path, body)
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for name, value := range header {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	r.handler.ServeHTTP(recorder, request)
	return page{status: recorder.Code, body: recorder.Body.String(), header: recorder.Header()}
}

func (r *rig) get(path string) page { return r.do(http.MethodGet, path, nil, nil) }

func (r *rig) press(path, value string) page {
	return r.do(http.MethodPost, path, url.Values{fieldDecision: {value}}, nil)
}

func (r *rig) expectCount(want int) {
	r.t.Helper()
	if got := r.desk.count(); got != want {
		r.t.Fatalf("%d answers were recorded, want %d", got, want)
	}
}

func expectText(t *testing.T, got page, status int, text string) {
	t.Helper()
	if got.status != status || !strings.Contains(got.body, text) {
		t.Fatalf("got %d %q, want %d with %q", got.status, got.body, status, text)
	}
}

func (r *rig) redeem(path, value, challenge string) page {
	return r.do(http.MethodPost, path+"/redeem", url.Values{fieldDecision: {value}, fieldChallenge: {challenge}}, nil)
}

func (r *rig) high() string {
	return r.link(func(l *mailconfirm.Link) { l.High = true })
}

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
