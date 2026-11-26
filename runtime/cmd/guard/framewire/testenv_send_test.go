package framewire

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/connections"
)

// mailConnection is the mail connection the held messages of these tests are for.
const mailConnection = "company-mail"

// heldID is the id of the held message whose opaque reference the step was given in its mail-shaped answer. The
// answer never carries the id itself.
func heldID(t *testing.T, env *TestEnv, answer map[string]any) string {
	t.Helper()
	if answer["held"] != true {
		t.Fatalf("the message was not held: %+v", answer)
	}
	reference := strings.TrimSuffix(strings.TrimPrefix(answer["id"].(string), "<held-"), "@held.invalid>")
	for _, held := range env.Guard().Held() {
		if strings.Contains(answer["id"].(string), held.ID) {
			t.Fatalf("the step was told the held id %s", held.ID)
		}
		if env.Guard().Reference(held.ID) == reference {
			return held.ID
		}
	}
	t.Fatalf("no held message has the reference %q", reference)
	return ""
}

// consoleServer is the guard as the route sees it: the console person a call is signed in as, or none for a call that
// carries an API key.
type consoleServer struct {
	fakeServer
	person *callers.Person
}

func (c *consoleServer) SignedIn(*http.Request) (callers.Person, bool) {
	if c.person == nil {
		return callers.Person{}, false
	}
	return *c.person, true
}

// signedIn is a console person whose sign-in subject is the address given.
func signedIn(address string) *callers.Person {
	return &callers.Person{Kind: "user", Issuer: "company", Subject: address}
}

// sendRoute posts a send-to-me for one held message on the mounted route, as the person given or, when nil, as a
// call carrying an API key.
func sendRoute(t *testing.T, env *TestEnv, person *callers.Person, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	routes := env.routes()
	if len(routes) != 1 || routes[0].pattern != HeldPattern {
		t.Fatalf("the routes were %+v", routes)
	}
	mux := http.NewServeMux()
	mux.Handle(routes[0].pattern, routes[0].handler(&consoleServer{person: person}))
	rec := httptest.NewRecorder()
	path := "/api/test-environment/held/" + id + "/send-to-me"
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, path,
		strings.NewReader(body)))
	return rec
}

type brokenMail struct{ mailbox }

func (*brokenMail) Run(context.Context, connections.Tool, any) (any, error) {
	return nil, errors.New("the mail server is down")
}

// @obligation UE-31
// @obligation AC-44
// TestUE31SendItToMeInsteadSendsTheHeldMessageOnlyToThePerson proves the console's "send it to me instead": a held
// message goes, through the mail tool it was held from, to the signed-in person's own address and to nobody else,
// only when that address is inside the reach, and is then gone.
func TestUE31SendItToMeInsteadSendsTheHeldMessageOnlyToThePerson(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	out, err := r.wrap.Run(context.Background(), connections.Tool{Connection: mailConnection, Name: "send"},
		map[string]any{"to": []any{"stranger@example.org"}, "cc": "boss@other.test", "subject": "hi", "body": "b"})
	if err != nil {
		t.Fatal(err)
	}
	id := heldID(t, r.env, out.(map[string]any))
	person := signedIn(" QA@gmail.com ")
	for _, c := range []struct {
		name, id, body string
		person         *callers.Person
		want           int
	}{
		{"not JSON", id, `to`, person, http.StatusBadRequest},
		{"a person outside the reach", id, ``, signedIn("stranger@example.org"), http.StatusForbidden},
		{"an id not kept", "0000", ``, person, http.StatusNotFound},
		{"to the person", id, ` {} `, person, http.StatusOK},
		{"sent already", id, ``, person, http.StatusNotFound},
	} {
		if rec := sendRoute(t, r.env, c.person, c.id, c.body); rec.Code != c.want {
			t.Fatalf("%s answered %d %s, want %d", c.name, rec.Code, rec.Body, c.want)
		}
	}
	if len(r.box.sent) != 1 {
		t.Fatalf("sent %d messages", len(r.box.sent))
	}
	sent := r.box.sent[0]
	if to, ok := sent["to"].([]any); !ok || len(to) != 1 || to[0] != qaAddress || sent["cc"] != nil ||
		sent["subject"] != "hi" {
		t.Fatalf("the held message went out as %+v", sent)
	}
}

// @obligation UE-31
// @obligation AC-44
// TestUE31SendItToMeRefusesAnAPIKeyAndTheHoldStays proves no app or agent can release a held first contact: a call
// with an API key is refused with send-to-me-person-only, even holding the real id, and the message stays held and
// its connection unchecked until a person sends it to themselves.
func TestUE31SendItToMeRefusesAnAPIKeyAndTheHoldStays(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	answer := r.send(qaAddress)
	id := heldID(t, r.env, answer)
	reference := strings.TrimSuffix(strings.TrimPrefix(answer["id"].(string), "<held-"), "@held.invalid>")
	for _, tried := range []string{id, reference} {
		rec := sendRoute(t, r.env, nil, tried, `{}`)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), CodePersonOnly) {
			t.Fatalf("an API key answered %d %s", rec.Code, rec.Body)
		}
	}
	if rec := sendRoute(t, r.env, signedIn(qaAddress), reference, ``); rec.Code != http.StatusNotFound {
		t.Fatalf("the reference the step was told released the message: %d %s", rec.Code, rec.Body)
	}
	if again := r.send(qaAddress); again["held"] != true || len(r.box.sent) != 0 {
		t.Fatalf("the first contact was let through with no person: %+v", again)
	}
	if rec := sendRoute(t, r.env, signedIn(qaAddress), id, ``); rec.Code != http.StatusOK {
		t.Fatalf("the person's send answered %d %s", rec.Code, rec.Body)
	}
	if after := r.send(qaAddress); after["sent"] != true {
		t.Fatalf("a checked connection still held: %+v", after)
	}
}

// @obligation UE-31
// @obligation AC-44
// TestUE31SendItToMeRefusesAnAddressInTheRequest proves the address is never the caller's choice: a body naming "to",
// or anything else, is refused with send-to-me-no-to and nothing is sent.
func TestUE31SendItToMeRefusesAnAddressInTheRequest(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	id := heldID(t, r.env, r.send("stranger@example.org"))
	for _, body := range []string{`{"to":"qa@gmail.com"}`, `{"to":""}`, `{"cc":"x@example.test"}`, `null`, `[]`} {
		rec := sendRoute(t, r.env, signedIn(qaAddress), id, body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), CodeNoTo) {
			t.Fatalf("the body %s answered %d %s", body, rec.Code, rec.Body)
		}
	}
	if len(r.box.sent) != 0 {
		t.Fatalf("a refused send-to-me sent %d messages", len(r.box.sent))
	}
}

// @obligation UE-31
// TestUE31SendItToMeNeedsASignInThatCarriesAnAddress proves a person whose sign-in subject is not an address, or is
// outside the reach, is refused with send-to-me-no-address and the message stays held.
func TestUE31SendItToMeNeedsASignInThatCarriesAnAddress(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	id := heldID(t, r.env, r.send("stranger@example.org"))
	for _, subject := range []string{"00u-12345", "@gmail.com", "qa@", "qa @gmail.com", "a@b@c", "stranger@example.org"} {
		rec := sendRoute(t, r.env, signedIn(subject), id, ``)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), CodeNoAddress) {
			t.Fatalf("the subject %q answered %d %s", subject, rec.Code, rec.Body)
		}
	}
	if len(r.box.sent) != 0 || len(r.env.Guard().Held()) != 1 {
		t.Fatalf("a refused send-to-me changed the held messages")
	}
}

// @obligation UE-31
// TestUE31SendItToMeRefusesWhatCannotBeSent proves a guard with no mail seam, a mail server that fails and a held
// message that is not a held call each leave the message held and say why.
func TestUE31SendItToMeRefusesWhatCannotBeSent(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	id := heldID(t, r.env, r.send("stranger@example.org"))
	r.env.mail = &brokenMail{}
	if rec := sendRoute(t, r.env, signedIn(qaAddress), id, ``); rec.Code != http.StatusBadGateway {
		t.Fatalf("a failing mail server answered %d", rec.Code)
	}
	r.env.mail = nil
	if rec := sendRoute(t, r.env, signedIn(qaAddress), id, ``); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no mail seam answered %d", rec.Code)
	}
	r.env.mail = r.box
	odd, err := r.env.guard.Deliver(mailConnection, []string{"x@else.test"}, []byte(`"not a call"`))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.env.SendToMe(context.Background(), odd.HeldID, qaAddress); err == nil {
		t.Fatal("a held message that is not a call was sent")
	}
	var none *TestEnv
	if none.SendToMe(context.Background(), id, qaAddress) == nil || none.routes() != nil {
		t.Fatal("no test environment sent a message")
	}
	none.Purging(context.Background(), nil)
}

// @obligation UE-31
// TestUE31PurgingRunsAtOnceAndThenEachHour proves the purge tick deletes at start and again after each wait, until the
// guard stops.
func TestUE31PurgingRunsAtOnceAndThenEachHour(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	ctx, cancel := context.WithCancel(context.Background())
	waits := 0
	r.env.Purging(ctx, func(d time.Duration) <-chan time.Time {
		if d != time.Hour {
			t.Fatalf("waited %s", d)
		}
		waits++
		if waits == 2 {
			cancel()
			return nil
		}
		ready := make(chan time.Time, 1)
		ready <- time.Time{}
		return ready
	})
	if waits != 2 {
		t.Fatalf("waited %d times", waits)
	}
	done, stop := context.WithCancel(context.Background())
	stop()
	r.env.Purging(done, nil)
}
