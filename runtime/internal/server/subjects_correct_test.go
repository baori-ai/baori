package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
)

const (
	correctPath  = "/api/subjects/correct"
	aboutID      = "c-42"
	noteBefore   = "wants a refund"
	noteAfter    = "wants a new shirt"
	noteRecord   = "customer-notes.note"
	rightPerson  = `"personalData":true`
	otherPerson  = `"operator":true`
	stepUpNeeded = "step_up_required"
)

// movableClock is a clock a test moves by hand.
type movableClock struct {
	wallClock
	ahead time.Duration
}

func (c *movableClock) Now() time.Time { return time.Now().Add(c.ahead) }

// correctSite is a console with a step-up gate, one remembered note about customer c-42 and sara signed in.
type correctSite struct {
	*consoleSite
	memory  *memorystep.Store
	audit   *bytes.Buffer
	clock   *movableClock
	session *http.Cookie
}

func newCorrectSite(t *testing.T, mark string) *correctSite {
	t.Helper()
	made := &correctSite{audit: &bytes.Buffer{}, clock: &movableClock{}}
	gate := stepup.New(stepup.Config{Environment: consoleEnvironment}, stepup.NewMemoryStore(), made.clock,
		goodConfirmations{})
	made.consoleSite = newConsoleSite(t, gated(gate), func(o *server.Options) {
		o.Subjects.Audit, made.memory = slog.New(slog.NewJSONHandler(made.audit, nil)), o.Subjects.Memory
	})
	file := `{"format":1,"people":{"sara":{"roles":[],"channels":{},"users":{"shop":"00u-sara"},` + mark + `}}}`
	if err := os.WriteFile(made.people, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	made.note(plan.VerbRemember, noteBefore)
	made.session = made.signIn()
	return made
}

// note runs one memory step on the note about c-42, as a run would, and gives what it answered.
func (s *correctSite) note(verb, text string) string {
	s.t.Helper()
	line := memorystep.Line{
		Step: &plan.Step{
			ID: "recall-note", Kind: plan.KindMemory, Memory: "customer-notes", Verb: verb, SubjectKind: "customer",
			Shape: json.RawMessage(`{"type":"object","properties":{"note":{"type":"string"}}}`),
		},
		Subject: aboutID, Op: "op-" + verb + text, Writer: memory.Writer{Now: time.Now(), Run: "run_1", Agent: "support"},
	}
	if verb == plan.VerbRemember {
		line.With = map[string]any{"note": text}
	}
	outcome, err := memorystep.Run(context.Background(), s.memory, line)
	if err != nil {
		s.t.Fatal(err)
	}
	return fmt.Sprintf("%+v", outcome)
}

func (s *correctSite) post(path, body string, extra http.Header) (int, string) {
	s.t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path, strings.NewReader(body))
	request.Host = consoleHost
	request.Header = http.Header{originHeader: {consoleOrigin}, contentType: {jsonType}}
	for name, values := range extra {
		request.Header[name] = values
	}
	request.AddCookie(s.session)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(response)
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

// confirm asks for the call's own challenge and sends the call again confirmed.
func (s *correctSite) confirm(path, body string) (int, string) {
	s.t.Helper()
	asked := s.guardedCall(path, body, s.session, nil)
	if asked.status != http.StatusUnauthorized || asked.code != stepUpNeeded {
		s.t.Fatalf("%s asked for no step-up: %+v", path, asked)
	}
	return s.post(path, body, confirmed(asked.challenge))
}

func correction(record, text, seen string) string {
	data, _ := json.Marshal(map[string]string{
		"kind": "customer", "id": aboutID, "record": record, "text": text, "expected": seen,
	})
	return string(data)
}

// unchanged fails the test when the next recall gives anything but the first note.
func (s *correctSite) unchanged(what string) {
	s.t.Helper()
	if got := s.note(plan.VerbRecall, ""); !strings.Contains(got, noteBefore) {
		s.t.Fatalf("%s changed the record: %s", what, got)
	}
}

// @obligation AC-143
func TestAC143AMarkedPersonCorrectsARecordAfterStepUpAndTheNextRecallGivesTheNewText(t *testing.T) {
	s := newCorrectSite(t, rightPerson)
	if status, body := s.confirm("/api/subjects/show", subjectBody); status != http.StatusOK ||
		!strings.Contains(body, noteBefore) {
		t.Fatalf("the old text is not shown: %d %s", status, body)
	}
	if status, body := s.confirm(correctPath, correction(noteRecord, noteAfter, noteBefore)); status != http.StatusOK {
		t.Fatalf("the correction: %d %s", status, body)
	}
	if got := s.note(plan.VerbRecall, ""); !strings.Contains(got, noteAfter) || strings.Contains(got, noteBefore) {
		t.Fatalf("the next recall gives %s", got)
	}
	records := strings.Split(strings.TrimSpace(s.audit.String()), "\n")
	last := records[len(records)-1]
	if !strings.Contains(last, "sara") || !strings.Contains(last, "correct") || strings.Contains(last, noteAfter) {
		t.Fatalf("the audit says %s", last)
	}
}

// @obligation AC-143
func TestAC143APersonWithoutThePersonalDataMarkCorrectsNothingEvenAsOperator(t *testing.T) {
	s := newCorrectSite(t, otherPerson)
	body := correction(noteRecord, noteAfter, noteBefore)
	asked := s.guardedCall(correctPath, body, s.session, nil)
	status := asked.status
	if asked.challenge != "" {
		status, _ = s.post(correctPath, body, confirmed(asked.challenge))
	}
	if status != http.StatusForbidden {
		t.Fatalf("an operator without the mark: %d", status)
	}
	s.unchanged("an operator without the mark")
}

// @obligation AC-143
func TestAC143AMissingUsedOrOldStepUpCorrectsNothing(t *testing.T) {
	s := newCorrectSite(t, rightPerson)
	body := correction(noteRecord, noteAfter, noteBefore)
	missing := s.guardedCall(correctPath, body, s.session, nil)
	expect(t, "with no step-up", missing.code, stepUpNeeded)
	s.unchanged("a call with no step-up")
	other := correction(noteRecord, "something else", noteBefore)
	if status, _ := s.post(correctPath, other, confirmed(missing.challenge)); status == http.StatusOK {
		t.Fatal("a step-up for one text confirmed another text")
	}
	s.unchanged("a step-up for another text")
	old := s.guardedCall(correctPath, body, s.session, nil)
	s.clock.ahead = time.Hour
	if status, _ := s.post(correctPath, body, confirmed(old.challenge)); status == http.StatusOK {
		t.Fatal("an old step-up was taken")
	}
	s.unchanged("an old step-up")
}

// @obligation AC-143
func TestAC143AnEmptyTextAnUnknownRecordAndAChangedRecordAreRefusedAndChangeNothing(t *testing.T) {
	s := newCorrectSite(t, rightPerson)
	for what, given := range map[string]struct {
		body   string
		status int
	}{
		"an empty text":     {correction(noteRecord, "", noteBefore), http.StatusBadRequest},
		"an unknown record": {correction("other-notes.note", noteAfter, noteBefore), http.StatusNotFound},
		"a changed record":  {correction(noteRecord, noteAfter, "what I read an hour ago"), http.StatusConflict},
	} {
		status, body := s.confirm(correctPath, given.body)
		if status != given.status {
			t.Errorf("%s: %d %s, want %d", what, status, body, given.status)
		}
		if status == http.StatusConflict && !strings.Contains(body, `"current":"`+noteBefore+`"`) {
			t.Errorf("the newer text is not in the refusal: %s", body)
		}
		s.unchanged(what)
	}
}
