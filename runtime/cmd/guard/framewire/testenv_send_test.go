package framewire

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// mailConnection is the mail connection the held messages of these tests are for.
const mailConnection = "company-mail"

// heldID is the id of a held message out of the mail-shaped answer the step was given.
func heldID(t *testing.T, answer map[string]any) string {
	t.Helper()
	if answer["held"] != true {
		t.Fatalf("the message was not held: %+v", answer)
	}
	return strings.TrimSuffix(strings.TrimPrefix(answer["id"].(string), "<held-"), "@held.invalid>")
}

// sendRoute posts a send-to-me for one held message on the mounted route.
func sendRoute(t *testing.T, env *TestEnv, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	routes := env.routes()
	if len(routes) != 1 || routes[0].pattern != HeldPattern {
		t.Fatalf("the routes were %+v", routes)
	}
	mux := http.NewServeMux()
	mux.Handle(routes[0].pattern, routes[0].handler(nil))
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
// TestUE31SendItToMeInsteadSendsTheHeldMessageOnlyToThePerson proves the console's "send it to me instead": a held
// message goes, through the mail tool it was held from, to the one person who asked and to nobody else, only when that
// person is inside the reach, and is then gone.
func TestUE31SendItToMeInsteadSendsTheHeldMessageOnlyToThePerson(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	out, err := r.wrap.Run(context.Background(), connections.Tool{Connection: mailConnection, Name: "send"},
		map[string]any{"to": []any{"stranger@example.org"}, "cc": "boss@other.test", "subject": "hi", "body": "b"})
	if err != nil {
		t.Fatal(err)
	}
	id := heldID(t, out.(map[string]any))
	for _, c := range []struct {
		name, id, body string
		want           int
	}{
		{"no address", id, `{}`, http.StatusBadRequest},
		{"not JSON", id, `to`, http.StatusBadRequest},
		{"outside the reach", id, `{"to":"stranger@example.org"}`, http.StatusForbidden},
		{"an id not kept", "0000", `{"to":"qa@gmail.com"}`, http.StatusNotFound},
		{"to the person", id, `{"to":" QA@gmail.com "}`, http.StatusOK},
		{"sent already", id, `{"to":"qa@gmail.com"}`, http.StatusNotFound},
	} {
		if rec := sendRoute(t, r.env, c.id, c.body); rec.Code != c.want {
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
// TestUE31SendItToMeRefusesWhatCannotBeSent proves a guard with no mail seam, a mail server that fails and a held
// message that is not a held call each leave the message held and say why.
func TestUE31SendItToMeRefusesWhatCannotBeSent(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	id := heldID(t, r.send("stranger@example.org"))
	r.env.mail = &brokenMail{}
	if rec := sendRoute(t, r.env, id, `{"to":"qa@gmail.com"}`); rec.Code != http.StatusBadGateway {
		t.Fatalf("a failing mail server answered %d", rec.Code)
	}
	r.env.mail = nil
	if rec := sendRoute(t, r.env, id, `{"to":"qa@gmail.com"}`); rec.Code != http.StatusServiceUnavailable {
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
