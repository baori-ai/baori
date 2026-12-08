package tickets_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/tickets"
)

type host struct {
	answers []any
	err     error
	first   bool
}

func (h *host) AnswerTicket(_ tickets.Ref, payload any) (bool, error) {
	h.answers = append(h.answers, payload)
	return h.first, h.err
}

func post(t *testing.T, handler http.Handler, method, path, kind, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAC117TheTicketRouteAnswersEachRefusalAndNeverLogsTheToken(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := &host{first: true}
	clock := now()
	handler := tickets.Handler(h, keys(t).Ticket, func() time.Time { return clock }, logger)
	token := tickets.Token(keys(t).Ticket, ref())
	path := tickets.Path + token
	const json = "application/json"
	cases := []struct {
		name, method, path, kind, body string
		status                         int
		reply                          string
	}{
		{"accepted", http.MethodPost, path, json + "; charset=utf-8", `{"verified":true}`, 202, `{"status":"accepted"}`},
		{"a get", http.MethodGet, path, json, `{}`, 404, ""},
		{"a sub-path", http.MethodPost, path + "/more", json, `{}`, 404, ""},
		{"no token", http.MethodPost, tickets.Path, json, `{}`, 404, ""},
		{"an altered token", http.MethodPost, path + "x", json, `{}`, 404, ""},
		{"a form", http.MethodPost, path, "application/x-www-form-urlencoded", `a=1`, 400, ""},
		{"no content type", http.MethodPost, path, "", `{}`, 400, ""},
		{"broken json", http.MethodPost, path, json, `{"a":`, 400, ""},
		{"two values", http.MethodPost, path, json, `{} {}`, 400, ""},
		{"over 1 MiB", http.MethodPost, path, json, `"` + strings.Repeat("a", tickets.MaxBody) + `"`, 413, ""},
	}
	for _, c := range cases {
		rec := post(t, handler, c.method, c.path, c.kind, c.body)
		if rec.Code != c.status || strings.TrimSpace(rec.Body.String()) != c.reply {
			t.Errorf("%s: %d %q", c.name, rec.Code, rec.Body.String())
		}
	}
	if len(h.answers) != 1 {
		t.Errorf("the host got %d answers, want only the accepted one", len(h.answers))
	}
	laterAnswers(t, h, handler, path)
	clock = ref().Deadline
	if rec := post(t, handler, http.MethodPost, path, json, `{}`); rec.Code != 410 ||
		strings.TrimSpace(rec.Body.String()) != `{"error":"ticket_expired"}` {
		t.Errorf("an expired ticket: %d %s", rec.Code, rec.Body.String())
	}
	noTokenLogged(t, logs.String(), token)
}

func laterAnswers(t *testing.T, h *host, handler http.Handler, path string) {
	t.Helper()
	const json = "application/json"
	h.first = false
	if rec := post(t, handler, http.MethodPost, path, json, `{"verified":false}`); rec.Code != 200 ||
		strings.TrimSpace(rec.Body.String()) != `{"status":"already_received"}` {
		t.Errorf("a second answer: %d %s", rec.Code, rec.Body.String())
	}
	h.err = &tickets.Refused{Fields: []string{"/verified"}}
	rec := post(t, handler, http.MethodPost, path, json, `{"verified":"secret value"}`)
	if rec.Code != 422 || strings.Contains(rec.Body.String(), "secret value") ||
		strings.TrimSpace(rec.Body.String()) != `{"error":"answer_refused","fields":["/verified"]}` {
		t.Errorf("a refused answer: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(h.err.Error(), "/verified") {
		t.Error("the refusal names its field")
	}
	h.err = tickets.ErrGone
	if rec := post(t, handler, http.MethodPost, path, json, `{}`); rec.Code != 404 || rec.Body.Len() != 0 {
		t.Errorf("a gone ticket: %d %s", rec.Code, rec.Body.String())
	}
	h.err = errors.New("the store is down")
	if rec := post(t, handler, http.MethodPost, path, json, `{}`); rec.Code != 500 {
		t.Errorf("a failed answer: %d", rec.Code)
	}
}

func noTokenLogged(t *testing.T, logged, token string) {
	t.Helper()
	for _, outcome := range []string{"accepted", "already_received", "schema_refused", "expired"} {
		if !strings.Contains(logged, `"outcome":"`+outcome+`"`) ||
			!strings.Contains(logged, `"runId":"run_1"`) {
			t.Errorf("no log line records the %s outcome with its run", outcome)
		}
	}
	signature := token[strings.Index(token, ".")+1:]
	if strings.Contains(logged, token) || strings.Contains(logged, signature) ||
		strings.Contains(logged, "/tickets/") {
		t.Error("a log line holds the token or the address")
	}
}

// AC-20 FR-29: a different answer to an answered step is refused with 409 already answered and logged with its step;
// a check the desk cannot make is told to retry later.
func TestAC20ADifferentAnswerIsRefusedAsAlreadyAnsweredAndLogged(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	clock := now()
	path := tickets.Path + tickets.Token(keys(t).Ticket, ref())
	for _, c := range []struct {
		err    error
		status int
	}{{tickets.ErrAnswered, http.StatusConflict}, {tickets.ErrRetryLater, http.StatusServiceUnavailable}} {
		handler := tickets.Handler(&host{err: c.err}, keys(t).Ticket, func() time.Time { return clock }, logger)
		if rec := post(t, handler, http.MethodPost, path, "application/json", `{"verified":false}`); rec.Code != c.status {
			t.Fatalf("%v gave %d %s", c.err, rec.Code, rec.Body)
		}
	}
	if !strings.Contains(logs.String(), `"outcome":"already_answered"`) || !strings.Contains(logs.String(), `"step"`) {
		t.Fatalf("the refusal was not logged with its step: %s", logs.String())
	}
}
