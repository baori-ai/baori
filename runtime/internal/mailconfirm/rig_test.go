package mailconfirm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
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
