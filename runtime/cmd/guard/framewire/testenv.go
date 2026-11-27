package framewire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/testenv"
)

// TestEnv is what a non-production guard enforces on what leaves it: the reach, the held messages, the run ceiling and
// the first-contact hold, all from the verified policy feed (FR-39). Unset HeldFolder gives none and no error, so a
// production guard and a guard with no test environment are untouched.
type TestEnv struct {
	guard       *testenv.Guard
	feed        *PolicyFeed
	environment string
	now         func() time.Time
	// mail is the mail seam under the wrapper, which a held message is sent to a person through; set by Wrap.
	mail connector.Mailer
}

// NewTestEnv reads the settings of a test environment: the policy feed, this runtime's environment, the folder of
// held messages, the counts file and the guard's sealing secret. member says whether an address is a signed-in company
// member; nil says none is.
func NewTestEnv(in Inputs, member func(address string) bool) (*TestEnv, error) {
	folder := in.Env(HeldFolder)
	if folder == "" {
		return nil, nil
	}
	feed, environment := NewPolicyFeed(in), in.Env(PeersEnvironment)
	if feed == nil || environment == "" {
		return nil, missing(PolicyFeedPath, PeersEnvironment)
	}
	secret, err := memory.LiveKey(in.Env)
	if err != nil {
		return nil, fmt.Errorf("framewire: held messages: %w", err)
	}
	store, err := testenv.NewStore(folder, secret, in.Now)
	if err != nil {
		return nil, fmt.Errorf("framewire: %w", err)
	}
	t := &TestEnv{feed: feed, environment: environment, now: in.Now}
	t.guard, err = testenv.New(testenv.Options{
		Environment: environment, Clock: in.Now, View: t.view, Member: member, Store: store,
		Counts: countsSink(in.Env(GuardCounts), environment, in.Now), Logger: in.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("framewire: %w", err)
	}
	return t, nil
}

// view is the reach of this environment from the verified feed, false when the feed is closed.
func (t *TestEnv) view() (testenv.View, bool) {
	verified, ok := t.feed.Current()
	if !ok {
		return testenv.View{}, false
	}
	return testenv.ViewOf(verified, t.environment)
}

// enforced says whether the guard holds and refuses now. It does when the feed is closed, which fails closed, and when
// the policy names this environment; a verified policy that does not name it is a production runtime, left alone.
func (t *TestEnv) enforced() bool {
	verified, ok := t.feed.Current()
	if !ok {
		return true
	}
	_, named := verified.Policy.Environments[t.environment]
	return named
}

// countsSink writes the counts of the environment to the counts file, or nothing when none is set.
func countsSink(path, environment string, now func() time.Time) func(policyfeed.EnvCounts) error {
	if path == "" {
		return nil
	}
	return func(counts policyfeed.EnvCounts) error {
		return policyfeed.WriteCounts(path, policyfeed.Counts{
			Version: policyfeed.Version, WrittenAt: now().UTC(),
			Environments: map[string]policyfeed.EnvCounts{environment: counts},
		})
	}
}

// Guard is the enforcing guard, for the console that sends a held message to a person and for the engine that asks
// whether a run may start.
func (t *TestEnv) Guard() *testenv.Guard {
	if t == nil {
		return nil
	}
	return t.guard
}

// AdmitRun asks to start one run. A production runtime and a guard with no test environment always allow it; a test
// environment refuses the run past its ceiling with a sentence that says it runs again at midnight.
func (t *TestEnv) AdmitRun() error {
	if t == nil || !t.enforced() {
		return nil
	}
	if admitted := t.guard.Admit(); !admitted.Allowed {
		return fmt.Errorf("%w (at %s)", testenv.ErrPaused, admitted.ResumesAt.Format(time.RFC3339))
	}
	return nil
}

// Wrap makes a mail seam deliver only inside the reach. A message to anyone else, and the first message of a
// connection no person has checked, is held encrypted and the step is told it was sent; it never leaves the guard.
func (t *TestEnv) Wrap(inner connector.Mailer) connector.Mailer {
	if t == nil || inner == nil {
		return inner
	}
	t.mail = inner
	return &heldMail{Mailer: inner, env: t}
}

// heldCall is what a held message keeps, encrypted: the mail tool it was for and the input the step gave it, so a
// person can later send it to themselves through the same tool.
type heldCall struct {
	Tool  connections.Tool `json:"tool"`
	Input map[string]any   `json:"input"`
}

// ErrNoMail is a send-to-me on a guard whose mail seam is not wrapped: there is nothing to send the message through.
var ErrNoMail = errors.New("this guard has no mail connection to send a held message through")

// SendToMe sends one held message to a person instead of its recipients, through the mail tool it was held from, only
// when that person is inside the reach, then deletes it. Its other recipients are dropped: only the person gets it.
func (t *TestEnv) SendToMe(ctx context.Context, id, person string) error {
	if t == nil || t.mail == nil {
		return ErrNoMail
	}
	return t.guard.SendToMe(id, person, func(recipient string, message json.RawMessage) error {
		var call heldCall
		if err := json.Unmarshal(message, &call); err != nil || call.Input == nil {
			return testenv.ErrSealed
		}
		delete(call.Input, "cc")
		delete(call.Input, "bcc")
		call.Input["to"] = []any{recipient}
		_, err := t.mail.Run(ctx, call.Tool, call.Input)
		return err
	})
}

// purgeEvery is how often the held messages past seven days are deleted.
const purgeEvery = time.Hour

// Purging deletes the held messages that are seven days old at once and then every hour, until ctx ends. after is the
// wait between purges; nil waits on the wall clock.
func (t *TestEnv) Purging(ctx context.Context, after func(time.Duration) <-chan time.Time) {
	if t == nil {
		return
	}
	if after == nil {
		after = time.After
	}
	for {
		t.guard.Purge()
		select {
		case <-ctx.Done():
			return
		case <-after(purgeEvery):
		}
	}
}

type heldMail struct {
	connector.Mailer
	env *TestEnv
}

// Run delivers a message inside the reach and holds every other.
func (h *heldMail) Run(ctx context.Context, tool connections.Tool, input any) (any, error) {
	if !h.env.enforced() {
		return h.Mailer.Run(ctx, tool, input)
	}
	fields, _ := input.(map[string]any)
	raw, err := json.Marshal(heldCall{Tool: tool, Input: fields})
	if err != nil {
		return nil, &connector.Failure{Message: fmt.Sprintf("connection %s: the message cannot be kept: %v",
			tool.Connection, err)}
	}
	recipients := testenv.RecipientsOf(input)
	decision, err := h.env.guard.Deliver(tool.Connection, recipients, raw)
	if err != nil {
		return nil, &connector.Failure{Message: fmt.Sprintf("connection %s: the message was not delivered and could "+
			"not be held: %v", tool.Connection, err)}
	}
	if decision.Outcome == testenv.OutcomeDelivered {
		return h.Mailer.Run(ctx, tool, input)
	}
	subject, _ := fields["subject"].(string)
	return map[string]any{
		"id": "<held-" + h.env.guard.Reference(decision.HeldID) + "@held.invalid>", "from": "test-environment@held.invalid",
		"to": recipients, "subject": subject, "sentAt": h.env.now().UTC().Format(time.RFC3339), "held": true,
	}, nil
}

// HeldPattern is the console route that sends one held message to a person instead of its recipients: "send it to me
// instead". Only a signed-in console person may use it, and only for themselves: an API key is refused, and the
// message goes to the address of the person's own sign-in, never to an address the request names.
const HeldPattern = "POST /api/test-environment/held/{id}/send-to-me"

// maxSendBody caps the body of a send-to-me, which carries nothing.
const maxSendBody = 4 << 10

// The codes of a refused send-to-me.
const (
	// CodePersonOnly refuses a call that carries an API key, the dev key included: no app or agent may release a held
	// message, only a person who looks at it.
	CodePersonOnly = "send-to-me-person-only"
	// CodeNoTo refuses a body that names an address or anything else: the address is never the caller's choice.
	CodeNoTo = "send-to-me-no-to"
	// CodeNoAddress refuses a person whose sign-in carries no address this environment may reach.
	CodeNoAddress = "send-to-me-no-address"
)

// routes is the send-to-me route, none on a guard with no test environment.
func (t *TestEnv) routes() []route {
	if t == nil {
		return nil
	}
	return []route{{HeldPattern, func(s Server) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.serveSend(s, w, r) })
	}}}
}

func (t *TestEnv) serveSend(s Server, w http.ResponseWriter, r *http.Request) {
	person, signedIn := s.SignedIn(r)
	if !signedIn {
		refuse(w, http.StatusForbidden, CodePersonOnly,
			"Only a signed-in person can send a held message to themselves. An API key cannot.")
		return
	}
	if !emptyBody(w, r) {
		refuse(w, http.StatusBadRequest, CodeNoTo,
			"A held message goes only to your own address. Send an empty body: the guard reads your address from "+
				"your sign-in.")
		return
	}
	address, ok := ownAddress(person)
	if !ok {
		refuse(w, http.StatusForbidden, CodeNoAddress,
			"Your sign-in carries no email address, so the message stays held.")
		return
	}
	err := t.SendToMe(r.Context(), r.PathValue("id"), address)
	switch {
	case err == nil:
		answer(w, http.StatusOK, "")
	case errors.Is(err, testenv.ErrNotHeld):
		refuse(w, http.StatusForbidden, CodeNoAddress,
			"This test environment may not reach your address, so the message stays held.")
	case errors.Is(err, testenv.ErrNoHeld):
		answer(w, http.StatusNotFound, "That held message is not kept any more.")
	case errors.Is(err, ErrNoMail):
		answer(w, http.StatusServiceUnavailable, "This guard has no mail connection to send the message through.")
	default:
		answer(w, http.StatusBadGateway, "The message could not be sent. It stays held; try again.")
	}
}

// emptyBody says whether a send-to-me carries nothing: no body, or an empty JSON object. A body that names an address
// or anything else is refused.
func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSendBody))
	if err != nil {
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	var fields map[string]json.RawMessage
	return json.Unmarshal(raw, &fields) == nil && fields != nil && len(fields) == 0
}

// ownAddress is the email address of a signed-in person: the subject of their sign-in when it is one address. A
// subject that is not an address (a number some sign-in services give) has none, and the message stays held.
func ownAddress(person callers.Person) (string, bool) {
	address := strings.ToLower(strings.TrimSpace(person.Subject))
	local, domain, found := strings.Cut(address, "@")
	if !found || local == "" || domain == "" || strings.ContainsAny(address, " \t\r\n") ||
		strings.Contains(domain, "@") {
		return "", false
	}
	return address, true
}

// answer writes the send-to-me reply: sent, or the sentence of why not.
func answer(w http.ResponseWriter, status int, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if sentence == "" {
		_, _ = w.Write([]byte(`{"sent":true}` + "\n"))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"error": sentence})
}

// refuse writes a refused send-to-me with its code and the sentence of why.
func refuse(w http.ResponseWriter, status int, code, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "error": sentence})
}
