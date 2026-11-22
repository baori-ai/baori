package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/server/guarded"
)

const person = "acme#sara"

func faqRef() hooks.EntryRef {
	return hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyKnowledge, Set: setFAQ, Entry: "refunds"}
}

type stepClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *stepClock) Sleep(context.Context, time.Duration) error { return nil }

func (c *stepClock) move(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(by)
}

// passkey confirms the confirmation "good" for the person a challenge was made for, and nothing else.
type passkey struct{ clock *stepClock }

func (p passkey) VerifyConfirmation(
	_ context.Context, confirmation string, want stepup.Expected,
) (stepup.Signed, error) {
	if confirmation != goodConfirmation {
		return stepup.Signed{}, errors.New("the passkey did not finish")
	}
	return stepup.Signed{Person: want.Person, AuthTime: p.clock.Now(), AMR: []string{stepup.MethodPasskey}}, nil
}

// guardedUndo is the undo route behind the real step-up gate, as the guard mounts it through Server.Guard.
func guardedUndo(t *testing.T, d Deps, clock *stepClock) http.Handler {
	t.Helper()
	route, found := guarded.Find(guarded.PatternLearnedUndo)
	if !found {
		t.Fatal("the undo pattern is not guarded")
	}
	gate := stepup.New(stepup.Config{Environment: "test"}, stepup.NewMemoryStore(), clock, passkey{clock: clock})
	caller := func(*http.Request) (stepup.Signed, bool, string) {
		return stepup.Signed{Person: person, AuthTime: clock.Now(), AMR: []string{stepup.MethodPasskey}}, true, ""
	}
	mux := http.NewServeMux()
	mux.Handle(PatternUndo, guarded.Wrap(gate, route, caller, Handler(d)))
	return mux
}

func call(
	ctx context.Context, h http.Handler, method, path string, headers map[string]string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader("{}"))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	return recorder
}

func challengeOf(t *testing.T, answer *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code      string `json:"code"`
		Challenge struct {
			ID string `json:"id"`
		} `json:"challenge"`
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil || answer.Code != http.StatusUnauthorized ||
		body.Code != stepup.CodeStepUpRequired || body.Challenge.ID == "" {
		t.Fatalf("the undo answered %d %s, want a step-up challenge", answer.Code, answer.Body)
	}
	return body.Challenge.ID
}

// @obligation AC-48
// TestUndoWithoutStepUpIsRefused proves undo changes nothing without a confirmed person: no step-up, a failed one and
// an expired one each leave the entry as it was, and a passed one restores the previous version.
func TestUndoWithoutStepUpIsRefused(t *testing.T) {
	l := newLayer(t, faqRef(), `"first"`, `"second"`)
	d := Deps{Layer: l, Versions: l.versions}
	path := "/api/learning/learned/" + faqRef().ID() + "/undo"
	if got := call(context.Background(), Handler(d), http.MethodPost, path, nil); got.Code != http.StatusUnauthorized {
		t.Errorf("an undo with no confirmed person answered %d", got.Code)
	}
	clock := &stepClock{at: now()}
	h := guardedUndo(t, d, clock)
	failed := challengeOf(t, call(context.Background(), h, http.MethodPost, path, nil))
	refusedFail := call(context.Background(), h, http.MethodPost, path, map[string]string{
		stepup.HeaderChallenge: failed, stepup.HeaderConfirmation: "bad",
	})
	expired := challengeOf(t, call(context.Background(), h, http.MethodPost, path, nil))
	clock.move(time.Hour)
	refusedLate := call(context.Background(), h, http.MethodPost, path, map[string]string{
		stepup.HeaderChallenge: expired, stepup.HeaderConfirmation: goodConfirmation,
	})
	if refusedFail.Code < 400 || refusedLate.Code < 400 || bodyOf(t, l, faqRef()) != `"second"` {
		t.Fatalf("a failed step-up answered %d, an expired one %d, and the entry is %s",
			refusedFail.Code, refusedLate.Code, bodyOf(t, l, faqRef()))
	}
	checkPassedUndo(t, h, l, path)
}

func checkPassedUndo(t *testing.T, h http.Handler, l *layer, path string) {
	t.Helper()
	passed := challengeOf(t, call(context.Background(), h, http.MethodPost, path, nil))
	done := call(context.Background(), h, http.MethodPost, path, map[string]string{
		stepup.HeaderChallenge: passed, stepup.HeaderConfirmation: goodConfirmation,
	})
	if done.Code != http.StatusOK || bodyOf(t, l, faqRef()) != `"first"` {
		t.Fatalf("a passed step-up answered %d %s and the entry is %s", done.Code, done.Body, bodyOf(t, l, faqRef()))
	}
	var answer struct {
		Entry Row `json:"entry"`
	}
	if err := json.Unmarshal(done.Body.Bytes(), &answer); err != nil || answer.Entry.Version != 3 ||
		answer.Entry.UndoOf != 2 || answer.Entry.WrittenBy != person {
		t.Errorf("the undo gave %+v and %v", answer.Entry, err)
	}
}

func signed(ctx context.Context) context.Context {
	return stepup.WithSigned(ctx, stepup.Signed{Person: person, AuthTime: now()})
}

func TestTheLearnedListShowsOriginEvidenceApproverAndVersions(t *testing.T) {
	l := newLayer(t, faqRef(), `"first"`, `"second"`)
	h := Handler(Deps{Layer: l, Versions: l.versions})
	listed := call(context.Background(), h, http.MethodGet, "/api/learning/learned?set=faq", nil)
	var page struct {
		Entries []Row  `json:"entries"`
		Cursor  string `json:"cursor"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &page); err != nil || len(page.Entries) != 1 ||
		page.Cursor != "next-page" {
		t.Fatalf("the list answered %d %s", listed.Code, listed.Body)
	}
	checkLearnedRow(t, page.Entries[0])
	checkVersionsListed(t, h)
}

func checkLearnedRow(t *testing.T, row Row) {
	t.Helper()
	if row.Origin != "learned" || row.ApprovedBy != ownerOmar || row.Evidence[0] != runOne || row.Version != 2 ||
		row.ID != faqRef().ID() || row.Lesson != lessonID {
		t.Errorf("the row is %+v", row)
	}
}

func checkVersionsListed(t *testing.T, h http.Handler) {
	t.Helper()
	versions := call(context.Background(), h, http.MethodGet, "/api/learning/learned/"+faqRef().ID()+"/versions", nil)
	var kept struct {
		Versions []Row `json:"versions"`
	}
	if err := json.Unmarshal(versions.Body.Bytes(), &kept); err != nil || len(kept.Versions) != 2 {
		t.Errorf("the versions answered %d %s", versions.Code, versions.Body)
	}
	if empty := RowOf(hooks.Version{Ref: faqRef()}); empty.Evidence == nil {
		t.Error("a row with no evidence gave null")
	}
}

func TestSwitchOffAndUndoRefuseWhatTheyCannotChange(t *testing.T) {
	l := newLayer(t, faqRef(), `"first"`)
	h := Handler(Deps{Layer: l, Versions: l.versions})
	off := call(signed(context.Background()), h, http.MethodPost, "/api/learning/learned/"+faqRef().ID()+"/off", nil)
	if off.Code != http.StatusOK || !strings.Contains(off.Body.String(), `"state":"off"`) {
		t.Errorf("switch off answered %d %s", off.Code, off.Body)
	}
	other := hooks.EntryRef{Tenant: tenantAcme, Family: hooks.FamilyKnowledge, Set: setFAQ, Entry: "refunds"}
	single := newLayer(t, faqRef(), `"only"`)
	for path, want := range map[string]int{
		"/api/learning/learned/" + other.ID() + "/undo":     http.StatusNotFound,
		"/api/learning/learned/not-an-id/undo":              http.StatusNotFound,
		"/api/learning/learned/" + other.ID() + "/versions": http.StatusNotFound,
	} {
		method := http.MethodPost
		if strings.HasSuffix(path, "versions") {
			method = http.MethodGet
		}
		if got := call(signed(context.Background()), h, method, path, nil); got.Code != want {
			t.Errorf("%s answered %d, want %d", path, got.Code, want)
		}
	}
	first := call(signed(context.Background()), Handler(Deps{Layer: single, Versions: single.versions}), http.MethodPost,
		"/api/learning/learned/"+faqRef().ID()+"/undo", nil)
	if first.Code != http.StatusConflict {
		t.Errorf("undo of a first version answered %d", first.Code)
	}
}

func TestAStoreFailureSaysNothingOfTheStore(t *testing.T) {
	l := newLayer(t, faqRef(), `"first"`, `"second"`)
	l.fail = errors.New("pq: relation entry_versions is locked by pid 77")
	h := Handler(Deps{Layer: l, Versions: failingVersions{l.versions}})
	for _, got := range []*httptest.ResponseRecorder{
		call(context.Background(), h, http.MethodGet, "/api/learning/learned", nil),
		call(context.Background(), h, http.MethodGet, "/api/learning/learned/"+faqRef().ID()+"/versions", nil),
		call(signed(context.Background()), h, http.MethodPost, "/api/learning/learned/"+faqRef().ID()+"/undo", nil),
	} {
		if got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "pid") {
			t.Errorf("a store failure answered %d %s", got.Code, got.Body)
		}
	}
	if got := statusOf(context.Canceled); got != http.StatusServiceUnavailable {
		t.Errorf("a cancelled call maps to %d", got)
	}
}

type failingVersions struct{ hooks.Versions }

func (failingVersions) List(context.Context, hooks.EntryRef, int) ([]hooks.Version, error) {
	return nil, errors.New("pq: pid 77")
}
