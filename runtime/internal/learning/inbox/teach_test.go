package inbox

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// teaching keeps corrections and starts Momo's teach entry, recording both.
type teaching struct {
	kept    []Correction
	started []Correction
	fail    error
}

func (t *teaching) Keep(_ context.Context, _ string, c Correction) error {
	if t.fail != nil {
		return t.fail
	}
	t.kept = append(t.kept, c)
	return nil
}

func (t *teaching) Teach(_ context.Context, _ string, c Correction) (string, error) {
	t.started = append(t.started, c)
	return "run-momo-teach", nil
}

func teachDeps(taught *teaching) Deps {
	return Deps{
		Teach: taught, Starter: taught, Clock: now, IDs: func() string { return "T-1" },
		Person: func(*http.Request) (string, bool) { return person, true },
	}
}

func teachCall(d Deps, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/learning/teach",
		strings.NewReader(body))
	recorder := httptest.NewRecorder()
	Handler(d).ServeHTTP(recorder, request)
	return recorder
}

// @obligation AC-51
// TestTeachStartsMomoAtOnce proves a person's correction of one run is kept and Momo's teach entry starts for that
// agent at once, started by that person.
func TestTeachStartsMomoAtOnce(t *testing.T) {
	taught := &teaching{}
	got := teachCall(teachDeps(taught), `{"agent":"refund","run":"run-7","correction":{"amount":"40.00"}}`)
	if got.Code != http.StatusAccepted || !strings.Contains(got.Body.String(), `"run":"run-momo-teach"`) {
		t.Fatalf("the teach answered %d %s", got.Code, got.Body)
	}
	if len(taught.kept) != 1 || len(taught.started) != 1 {
		t.Fatalf("kept %v and started %v", taught.kept, taught.started)
	}
	checkCorrection(t, taught.started[0])
}

func checkCorrection(t *testing.T, c Correction) {
	t.Helper()
	if c.ID != "T-1" || c.Agent != agentRefund || c.Run != "run-7" || c.TaughtBy != person || !c.At.Equal(now()) ||
		string(c.Correction) != `{"amount":"40.00"}` {
		t.Errorf("the correction is %+v", c)
	}
}

func TestTeachRefusesABadCorrectionAndNobody(t *testing.T) {
	for _, body := range []string{
		`{`, `{"agent":"Refund","run":"r","correction":{"a":1}}`, `{"agent":"refund","correction":{"a":1}}`,
		`{"agent":"refund","run":"r","correction":{}}`, `{"agent":"refund","run":"r","correction":[1]}`,
		`{"agent":"refund","run":"r","correction":{"a":"` + strings.Repeat("x", TeachLimit) + `"}}`,
	} {
		if got := teachCall(teachDeps(&teaching{}), body); got.Code != http.StatusBadRequest {
			t.Errorf("%.40s answered %d", body, got.Code)
		}
	}
	nobody := teachDeps(&teaching{})
	nobody.Person = nil
	if got := teachCall(nobody, `{"agent":"refund","run":"r","correction":{"a":1}}`); got.Code != http.StatusUnauthorized {
		t.Errorf("a teach by nobody answered %d", got.Code)
	}
	failing := &teaching{fail: errors.New("disk full")}
	if got := teachCall(teachDeps(failing), `{"agent":"refund","run":"r","correction":{"a":1}}`); got.Code != 500 ||
		len(failing.started) != 0 {
		t.Errorf("a failed keep answered %d and started %v", got.Code, failing.started)
	}
}

type refusingStarter struct{ teaching }

func (refusingStarter) Teach(context.Context, string, Correction) (string, error) {
	return "", learning.ErrSwitchedOff
}

func TestTeachSaysWhenMomoCannotStart(t *testing.T) {
	d := teachDeps(&teaching{})
	d.Starter = refusingStarter{}
	if got := teachCall(d, `{"agent":"refund","run":"r","correction":{"a":1}}`); got.Code != http.StatusConflict {
		t.Errorf("a refused start answered %d", got.Code)
	}
}
