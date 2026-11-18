package controls_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const dev = "dev"

func call(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body)))
	found := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &found)
	return w.Code, found
}

// AC-18 AC-36.
func TestAC18AC36AKeyWithoutOperatorIsRefusedRecordedAndSeesOnlyTheState(t *testing.T) {
	s := memory.New()
	made, _ := service(t, s)
	operator := made.Handler(func(*http.Request) controls.Caller { return controls.Caller{Who: dev, Operator: true} })
	starter := made.Handler(func(*http.Request) controls.Caller { return controls.Caller{Who: "key:shop"} })
	if code, _ := call(t, operator, http.MethodPost, controls.Path+"/pause", `{"reason":"deploy"}`); code != 200 {
		t.Fatalf("the operator's pause gave %d", code)
	}
	if code, _ := call(t, starter, http.MethodPost, controls.Path+"/stop", `{}`); code != http.StatusForbidden {
		t.Fatalf("a starter's stop gave %d", code)
	}
	if held, _ := made.State(); held.Action != store.ControlPause {
		t.Errorf("the refused stop changed the state to %+v", held)
	}
	code, read := call(t, starter, http.MethodGet, controls.Path, "")
	state, _ := read["state"].(map[string]any)
	if code != 200 || state["action"] != store.ControlPause || state["who"] != nil || read["records"] != nil {
		t.Errorf("the starter read %d %v", code, read)
	}
	_, read = call(t, operator, http.MethodGet, controls.Path, "")
	if records, _ := read["records"].([]any); len(records) != 2 {
		t.Errorf("the operator read %v, want the pause and the refused stop", read["records"])
	}
}

// AC-20: a stale, unknown or broken control is refused and nothing changes.
func TestAC20AC59AStaleOrUnknownOrBrokenControlIsRefused(t *testing.T) {
	made, _ := service(t, memory.New())
	operator := made.Handler(func(*http.Request) controls.Caller { return controls.Caller{Who: dev, Operator: true} })
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, controls.Path + "/unpause", `{}`, http.StatusConflict},
		{http.MethodPost, controls.Path + "/pause", `{"revision":7}`, http.StatusConflict},
		{http.MethodPost, controls.Path + "/lift", `{}`, http.StatusNotFound},
		{http.MethodPost, controls.Path + "/held/stop", `{}`, http.StatusNotFound},
		{http.MethodPost, controls.Path + "/release", `{}`, http.StatusNotFound},
		{http.MethodPost, controls.Path + "/cancel", `{}`, http.StatusNotFound},
		{http.MethodPost, controls.Path + "/held/", `{}`, http.StatusNotFound},
		{http.MethodPost, controls.Path + "/pause", `not json`, http.StatusBadRequest},
		{http.MethodPost, controls.Path + "/held/cancel", `{"runs":["run_1"]}`, http.StatusOK},
		{http.MethodGet, controls.Path + "/pause", ``, http.StatusNotFound},
	} {
		if code, _ := call(t, operator, c.method, c.path, c.body); code != c.want {
			t.Errorf("%s %s gave %d, want %d", c.method, c.path, code, c.want)
		}
	}
	broken, _ := service(t, brokenRead{memory.New()})
	h := broken.Handler(func(*http.Request) controls.Caller { return controls.Caller{Operator: true} })
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if code, _ := call(t, h, method, controls.Path+map[string]string{"GET": "", "POST": "/stop"}[method], ""); code !=
			http.StatusServiceUnavailable {
			t.Errorf("%s on an unread state gave %d", method, code)
		}
	}
}

// AC-28: a control saved and recorded whose runs were not all brought in line is in force, so the caller is told it
// took effect, with a warning, and the sweep finishes the runs.
// Proves AC-28.
func TestAC28AControlInForceWhoseSettleFailedAnswersWithAWarning(t *testing.T) {
	made, e := service(t, memory.New())
	e.fail = errBroken
	operator := made.Handler(func(*http.Request) controls.Caller { return controls.Caller{Who: dev, Operator: true} })
	code, read := call(t, operator, http.MethodPost, controls.Path+"/stop", `{}`)
	state, _ := read["state"].(map[string]any)
	if code != http.StatusOK || state["action"] != store.ControlStop || read["warning"] == nil {
		t.Errorf("a stop whose settle failed gave %d %v", code, read)
	}
}
