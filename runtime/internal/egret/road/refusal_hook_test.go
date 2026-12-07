package road

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/planlimit"
)

// heard is an OnRefuse hook that keeps every code and environment it receives.
type heard struct {
	mu   sync.Mutex
	got  []string
	envs []string
}

func (h *heard) hook(code, environment string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.got = append(h.got, code)
	h.envs = append(h.envs, environment)
}

func (h *heard) want(t *testing.T, codes, environments []string) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Equal(h.got, codes) || !slices.Equal(h.envs, environments) {
		t.Fatalf("got %v %v, want %v %v", h.got, h.envs, codes, environments)
	}
}

// @obligation AC-04
// AC-04: the hook receives each code the desired and people routes refuse with, with the path environment or nothing,
// once per refusal, and never on an accepted request.
func TestAC04OnRefuseReceivesEveryRoadRefusalCode(t *testing.T) {
	rig := newDesiredRig(t)
	var ears heard
	desired := WithOnRefuse(NewDesiredHandler(rig.options), ears.hook)
	path := "/_baori/v1/environments/"
	send(t, desired, http.MethodPut, path+"production/desired", desiredType, desiredUpload(t, desiredDoc(staging, 5))).
		is(t, http.StatusConflict, chain.CodeDesiredOtherEnvironment)
	send(t, desired, http.MethodPut, path+staging+"/desired", "text/plain", nil).
		is(t, http.StatusBadRequest, chain.CodeWrongMediaType)
	send(t, desired, http.MethodPut, path+staging+"/desired", desiredType, desiredUpload(t, desiredDoc(staging, 5))).
		is(t, http.StatusCreated, "")
	people := WithOnRefuse(NewPeopleHandler(PeopleOptions{Policies: policies{digest: policyDigest}, Now: clockNow}),
		ears.hook)
	putPeople(t, people, "sha256:nope", nil).is(t, http.StatusBadRequest, chain.CodeDigestMismatch)
	ears.want(t,
		[]string{chain.CodeDesiredOtherEnvironment, chain.CodeWrongMediaType, chain.CodeDigestMismatch},
		[]string{"production", staging, ""})
}

// @obligation AC-04
// AC-04: refuseErr hands the hook a sentenced refusal's code, a named refusal's code and state-not-writable for any
// other error, also through a writer that wraps the hooked one.
func TestAC04OnRefuseReceivesTheCodesRefuseErrAnswers(t *testing.T) {
	var ears heard
	route := chain.DesiredRoute()
	errs := []error{
		planlimit.Error{Max: 2},
		egret.Refusal{Code: chain.CodeDesiredOldSequence},
		errors.New("disk full"),
	}
	for _, err := range errs {
		inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			base{now: clockNow}.refuseErr(wrapped{w}, route, err)
		})
		send(t, WithOnRefuse(inner, ears.hook), http.MethodPut, "/_baori/v1/environments/qa/desired", desiredType,
			nil)
	}
	ears.want(t,
		[]string{chain.CodePlanLimitEnvironments, chain.CodeDesiredOldSequence, chain.CodeStateNotWritable},
		[]string{"qa", "qa", "qa"})
}

// wrapped is a writer that wraps another and unwraps to it, as chain's policy-naming writer does.
type wrapped struct{ http.ResponseWriter }

func (w wrapped) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// @obligation AC-04
// AC-04: a refusal the route's body limit writes before any road handler runs reaches the hook too, once.
func TestAC04OnRefuseReceivesARefusalTheBodyLimitWrote(t *testing.T) {
	var ears heard
	people := WithOnRefuse(NewPeopleHandler(PeopleOptions{Policies: policies{digest: policyDigest}, Now: clockNow}),
		ears.hook)
	big := bytes.Repeat([]byte("a"), int(chain.PeopleMaxBody)+1)
	putPeople(t, people, "sha256:"+strings.Repeat("a", 64), big).is(t, http.StatusRequestEntityTooLarge,
		chain.CodeBodyTooLarge)
	ears.want(t, []string{chain.CodeBodyTooLarge}, []string{""})
}

// @obligation AC-04
// AC-04: an unset hook changes nothing: the handler answers each request byte for byte as it does unwrapped.
func TestAC04AnUnsetOnRefuseChangesNothing(t *testing.T) {
	rig := newDesiredRig(t)
	plain, hooked := NewDesiredHandler(rig.options), WithOnRefuse(NewDesiredHandler(rig.options), nil)
	for _, environment := range []string{"production", "Bad"} {
		path := "/_baori/v1/environments/" + environment + "/desired"
		body := desiredUpload(t, desiredDoc(staging, 5))
		a, b := answerOf(t, plain, path, body), answerOf(t, hooked, path, body)
		if a.Code != b.Code || a.Body.String() != b.Body.String() ||
			a.Header().Get(PolicyDigestHeader) != b.Header().Get(PolicyDigestHeader) {
			t.Fatalf("got %d %s, want %d %s", b.Code, b.Body, a.Code, a.Body)
		}
	}
}

func answerOf(t *testing.T, h http.Handler, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPut, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", desiredType)
	mux := http.NewServeMux()
	mux.Handle(chain.DesiredPattern, h)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// @obligation AC-04
// AC-04: a body the hook passes on is never served as HTML. A refusal the limiter writes reaches the hook once and
// keeps its JSON type, a body a handler writes with no type goes out as plain text, and every reply carries nosniff,
// also when the handler writes the status before the body.
func TestAC04ABodyTheHookPassesIsNeverServedAsHTML(t *testing.T) {
	var ears heard
	closed := &chain.Limiter{PerMinute: 1, Clock: clock{now: clockNow}}
	limited := WithOnRefuse(NewPeopleHandler(PeopleOptions{
		Policies: policies{digest: policyDigest}, Now: clockNow, Limiter: closed,
	}), ears.hook)
	got := putPeople(t, limited, "sha256:"+strings.Repeat("a", 64), nil)
	got.is(t, http.StatusTooManyRequests, chain.CodeTooManyUploads)
	servedAs(t, got.header, "application/json")
	ears.want(t, []string{chain.CodeTooManyUploads}, []string{""})

	page := []byte("<html><script>alert(1)</script></html>")
	untyped := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(page) })
	statusFirst := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(page)
	})
	for _, h := range []http.Handler{untyped, statusFirst} {
		w := httptest.NewRecorder()
		WithOnRefuse(h, ears.hook).ServeHTTP(w, httptest.NewRequestWithContext(context.Background(),
			http.MethodGet, "/x", http.NoBody))
		servedAs(t, w.Header(), plainType)
		if w.Body.String() != string(page) {
			t.Fatalf("the body changed: %q", w.Body)
		}
	}
	ears.want(t, []string{chain.CodeTooManyUploads}, []string{""})
}

// servedAs fails unless a reply names a media type and nosniff.
func servedAs(t *testing.T, header http.Header, media string) {
	t.Helper()
	if header.Get("Content-Type") != media || header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("served as %q nosniff %q, want %q nosniff", header.Get("Content-Type"),
			header.Get("X-Content-Type-Options"), media)
	}
}
