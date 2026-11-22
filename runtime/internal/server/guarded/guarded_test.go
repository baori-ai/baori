package guarded_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/server/guarded"
)

type clock struct{}

func (clock) Now() time.Time                             { return time.Unix(1_800_000_000, 0) }
func (clock) Sleep(context.Context, time.Duration) error { return nil }

const person = "egret#sara"

func gate() *stepup.Gate {
	return stepup.New(stepup.Config{Environment: "env"}, stepup.NewMemoryStore(), clock{}, nil)
}

func signedAs(name string) guarded.Caller {
	return func(*http.Request) (stepup.Signed, bool, string) {
		return stepup.Signed{Person: name, AuthTime: clock{}.Now()}, name != "", ""
	}
}

func serve(h http.Handler, method, path string) int {
	mux := http.NewServeMux()
	mux.Handle("/", h)
	for _, route := range guarded.Routes() {
		if strings.HasPrefix(route.Pattern, "POST ") {
			mux.Handle(route.Pattern, h)
		}
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader("{}")))
	return recorder.Code
}

// @obligation AC-28
func TestEveryGuardTableRouteAsksAConsolePerson(t *testing.T) {
	done := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	asked := map[string]string{
		guarded.PatternReload:         "/api/reload",
		guarded.PatternSubjects:       "/api/subjects/erase",
		guarded.PatternControls:       "/api/controls/stop",
		guarded.PatternSignIn:         "/api/sign-in/withdraw",
		guarded.PatternLearnedUndo:    "/api/learning/learned/entry-1/undo",
		guarded.PatternLearningSwitch: "/api/learning/switch",
	}
	for _, route := range guarded.Routes() {
		path, listed := asked[route.Pattern]
		if !listed {
			t.Fatalf("the guarded route %s has no case", route.Pattern)
		}
		expect(t, serve(guarded.Wrap(gate(), route, signedAs(person), done), http.MethodPost, path),
			http.StatusUnauthorized, path+" to a console person")
		expect(t, serve(guarded.Wrap(gate(), route, signedAs(""), done), http.MethodPost, path),
			http.StatusNoContent, path+" to a key caller")
		expect(t, serve(guarded.Wrap(nil, route, signedAs(person), done), http.MethodPost, path),
			http.StatusNoContent, path+" with no gate")
	}
}

func TestReadsAndUnlistedKinds(t *testing.T) {
	done := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	controls, _ := guarded.Find(guarded.PatternControls)
	expect(t, serve(guarded.Wrap(gate(), controls, signedAs(person), done), http.MethodGet, "/api/controls"),
		http.StatusNoContent, "the controls read")
	signIn, _ := guarded.Find(guarded.PatternSignIn)
	expect(t, serve(guarded.Wrap(gate(), signIn, signedAs(person), done), http.MethodPost, "/api/sign-in/list"),
		http.StatusNoContent, "the sign-in list")
	if _, found := guarded.Find("POST /api/nothing"); found {
		t.Fatal("an unknown pattern was found")
	}
	odd := guarded.Route{Pattern: "/x", Kind: func(*http.Request) (stepup.Kind, bool) { return "rename", true }}
	expect(t, serve(guarded.Wrap(gate(), odd, signedAs(person), done), http.MethodPost, "/x"),
		http.StatusForbidden, "an unlisted kind")
}

func expect(t *testing.T, got, want int, what string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s answered %d, want %d", what, got, want)
	}
}

// @obligation AC-29
func TestAnswerStepUpBindsTheApprovalAndBody(t *testing.T) {
	g := gate()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/approvals/a1",
		strings.NewReader(`{"decision":"approved"}`))
	answer, err := guarded.NewAnswer(g, request, "a1", person)
	if err != nil || !answer.Bound() {
		t.Fatalf("the answer step-up is %+v, %v", answer, err)
	}
	if confirmed, refused := answer.Redeem(request); confirmed || refused != nil {
		t.Fatal("an answer with no challenge was confirmed or refused")
	}
	recorder := httptest.NewRecorder()
	answer.Ask(recorder, request)
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), stepup.CodeStepUpRequired) {
		t.Fatalf("the ask answered %d %s", recorder.Code, recorder.Body.String())
	}
	request.Header.Set(stepup.HeaderChallenge, "unknown")
	if confirmed, refused := answer.Redeem(request); confirmed || refused == nil {
		t.Fatal("an unknown challenge confirmed an answer")
	}
}

func TestAnswerWithoutGateOrBody(t *testing.T) {
	if _, err := guarded.NewAnswer(gate(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/",
		failing{}), "a1", person); err == nil {
		t.Fatal("an unreadable answer was bound")
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader("{}"))
	unbound, _ := guarded.NewAnswer(nil, request, "a1", person)
	if unbound.Bound() {
		t.Fatal("a guard with no gate binds answers")
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, context.Canceled }

// @obligation AC-40
func TestOperatorKeyActionsAreAuditedByTheKeyName(t *testing.T) {
	var records []stepup.AuditRecord
	g := stepup.New(stepup.Config{Environment: "env", Audit: func(r stepup.AuditRecord) { records = append(records, r) }},
		stepup.NewMemoryStore(), clock{}, nil)
	done := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	keyed := func(*http.Request) (stepup.Signed, bool, string) { return stepup.Signed{}, false, "ops-cli" }
	subjects, _ := guarded.Find(guarded.PatternSubjects)
	expect(t, serve(guarded.Wrap(g, subjects, keyed, done), http.MethodPost, "/api/subjects/erase"),
		http.StatusNoContent, "an operator key erase")
	controls, _ := guarded.Find(guarded.PatternControls)
	expect(t, serve(guarded.Wrap(g, controls, keyed, done), http.MethodGet, "/api/controls"),
		http.StatusNoContent, "an operator key read")
	if len(records) != 1 {
		t.Fatalf("want one audit record for the one guarded action, got %+v", records)
	}
	r := records[0]
	if r.Who != "ops-cli" || r.Kind != stepup.KindSubjectErase || r.Target != "/api/subjects/erase" ||
		r.Outcome != stepup.OutcomeKeyed || r.At.IsZero() {
		t.Fatalf("the operator key record is %+v", r)
	}
}

// @obligation AC-8
// TestLearningRoutesNeedStepUp finds the undo of a learned entry and the Momo switch on the guarded table as
// production changes, asked of a console person behind step-up.
func TestLearningRoutesNeedStepUp(t *testing.T) {
	done := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for pattern, path := range map[string]string{
		guarded.PatternLearnedUndo:    "/api/learning/learned/entry-1/undo",
		guarded.PatternLearningSwitch: "/api/learning/switch",
	} {
		route, found := guarded.Find(pattern)
		if !found {
			t.Fatalf("%s is not on the guarded table", pattern)
		}
		kind, action := route.Kind(httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, nil))
		if !action || kind != stepup.KindProductionChange {
			t.Errorf("%s is %q (%v), want a production change", pattern, kind, action)
		}
		expect(t, serve(guarded.Wrap(gate(), route, signedAs(person), done), http.MethodPost, path),
			http.StatusUnauthorized, path+" without step-up")
	}
}
