package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/peers"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/server/guarded"
	"github.com/baori-ai/baori/runtime/internal/stream/pusher"
	"github.com/baori-ai/baori/runtime/internal/stream/refs"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// goodConfirmations takes a confirmation that names its challenge, signed in now by passkey, as the person asked.
type goodConfirmations struct{}

func (goodConfirmations) VerifyConfirmation(_ context.Context, c string, want stepup.Expected) (stepup.Signed, error) {
	if c != "confirmed-"+want.Challenge {
		return stepup.Signed{}, errors.New("not confirmed")
	}
	return stepup.Signed{Person: want.Person, AuthTime: want.Now, AMR: []string{stepup.MethodPasskey}}, nil
}

const consoleEnvironment = "prod"

type wallClock struct{}

func (wallClock) Now() time.Time                             { return time.Now() }
func (wallClock) Sleep(context.Context, time.Duration) error { return nil }

func newGate() *stepup.Gate {
	return stepup.New(stepup.Config{Environment: consoleEnvironment}, stepup.NewMemoryStore(), wallClock{},
		goodConfirmations{})
}

// gated adds the step-up gate and every service whose routes are guarded to a console site.
func gated(gate *stepup.Gate) func(*server.Options) {
	return func(o *server.Options) {
		made, _ := controls.New(o.Store, instantClock{})
		o.StepUp, o.Controls, o.SignIns = gate, made, fakeSignIns{pages: http.NotFoundHandler()}
		o.Subjects = &subjects.Service{
			Store: o.Store, Memory: &memorystep.Store{Driver: memoryfake.New(), Key: []byte("session key")},
		}
	}
}

type stepped struct {
	status    int
	code      string
	challenge string
}

func (s *consoleSite) guardedCall(path, body string, session *http.Cookie, extra http.Header) stepped {
	s.t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path,
		strings.NewReader(body))
	request.Host = consoleHost
	request.Header.Set(originHeader, consoleOrigin)
	request.Header.Set(contentType, jsonType)
	for name, values := range extra {
		request.Header[name] = values
	}
	request.AddCookie(session)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(response)
	data, _ := io.ReadAll(response.Body)
	var said struct {
		Code      string `json:"code"`
		Challenge struct {
			ID string `json:"id"`
		} `json:"challenge"`
	}
	_ = json.Unmarshal(data, &said)
	return stepped{status: response.StatusCode, code: said.Code, challenge: said.Challenge.ID}
}

// guardedPaths is one call on every route that changes secrets, production, deploys, approvers, cloud accounts or a
// person's data, by its guarded pattern.
func guardedPaths() map[string][]string {
	return map[string][]string{
		guarded.PatternReload:   {"/api/reload"},
		guarded.PatternSubjects: {"/api/subjects/show", "/api/subjects/erase", "/api/subjects/correct"},
		guarded.PatternControls: {"/api/controls/stop", "/api/controls/pause"},
		guarded.PatternSignIn:   {"/api/sign-in/withdraw", "/api/sign-in/link"},
	}
}

// mountedGuarded is one call on every guarded route another package serves and the guard mounts through Guard.
func mountedGuarded() map[string][]string {
	return map[string][]string{
		guarded.PatternLearnedUndo:    {"/api/learning/learned/entry-1/undo"},
		guarded.PatternLearningSwitch: {"/api/learning/switch"},
	}
}

// mountGuarded mounts each guarded route another package serves through Guard, as the guard's wiring does.
func mountGuarded(api *server.Server) {
	for pattern := range mountedGuarded() {
		api.Mount(pattern, api.Guard(pattern, http.NotFoundHandler()))
	}
}

// @obligation AC-8
// @obligation AC-28
func TestEveryGuardedRouteUsesTheGate(t *testing.T) {
	s := newConsoleSite(t, gated(newGate()))
	session := s.signIn()
	mountGuarded(s.server)
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	paths := guardedPaths()
	maps.Copy(paths, mountedGuarded())
	for _, route := range guarded.Routes() {
		calls, listed := paths[route.Pattern]
		if !listed {
			t.Fatalf("the guarded route %s is not proved", route.Pattern)
		}
		for _, path := range calls {
			got := s.guardedCall(path, `{"kind":"customer","id":"c1"}`, session, nil)
			if !askedOrRefused(path, got) {
				t.Fatalf("%s is served to a console person with no step-up: %+v", path, got)
			}
		}
	}
}

// notGuarded is the reviewed list of every route that changes something and is not behind the step-up gate, each with
// why. A new non-GET route fails TestAc28EveryChangingRouteIsGuardedOrReviewed until it is guarded or reviewed here.
func notGuarded() map[string]string {
	return map[string]string{
		"POST /api/runs":                        "starts a run; the door checks the key's run permission",
		"POST /api/approvals/{id}":              "an approver's answer; high-risk answers carry their own step-up",
		"POST /api/parked/{id}":                 "settles a parked write as the approver the door verified",
		"POST /api/runs/{id}/budget":            "an approver's budget answer for one run",
		"PUT /api/runs/{id}/notes":              "the notes the agent keeps for its own run",
		"POST /api/events":                      "an event delivery, signed per connector",
		"POST /mcp":                             "tool calls through the front door, checked per key",
		"POST /webhooks/{source}":               "a vendor delivery, signed per source",
		"POST /webhooks/{connection}/answers":   "a channel answer, signed by the vendor",
		"POST /api/channels/{connection}/press": "a channel button press, signed by the vendor",
		"POST /api/knowledge/sync/{step}":       "operator key only",
		"/sign-in/":                             "the sign-in flow of an entry",
		"/console/sign-in/":                     "the console sign-in flow itself",
		"POST /tickets/":                        "a slow tool's answer, bound to its ticket and rate limited",
		"POST /callbacks/models/{connection}":   "a model provider's webhook, signed by the provider",
		"/api/controls":                         "reads the controls; every press goes through the guarded /api/controls/",
		"/":                                     "the front door, checked per entry by key or sign-in",
		"POST /api/streams/pusher/auth":         "a stream subscription, checked against who may read the run",
		"POST /api/streams/websocket/ticket":    "a stream ticket, checked against who may read the run",
		"POST /api/streams/websocket/messages":  "the WebSocket API's own messages, signed with the ticket secret",
		"/approve/":                             "the email approval page; high-risk answers step up through the gate",
		"POST /peers/{entry...}":                "a call between agents, signed and listed, landing on the front door",
	}
}

// @obligation AC-28
// TestAc28EveryChangingRouteIsGuardedOrReviewed records every pattern Handler registers, with every optional route and
// every route the guard mounts switched on, and fails any route that is not GET only and is neither guarded nor on the
// reviewed list.
func TestAc28EveryChangingRouteIsGuardedOrReviewed(t *testing.T) {
	patterns := everyPattern(t)
	guardedPatterns := map[string]bool{}
	for _, route := range guarded.Routes() {
		guardedPatterns[route.Pattern] = true
	}
	reviewed := notGuarded()
	for _, pattern := range patterns {
		_, listed := reviewed[pattern]
		if !strings.HasPrefix(pattern, http.MethodGet+" ") && !guardedPatterns[pattern] && !listed {
			t.Errorf("%s changes something and is neither guarded nor on the reviewed list", pattern)
		}
	}
	for pattern := range reviewed {
		if !slices.Contains(patterns, pattern) {
			t.Errorf("the reviewed list names %s, which Handler no longer registers", pattern)
		}
	}
	for pattern := range guardedPatterns {
		if !slices.Contains(patterns, pattern) {
			t.Errorf("the guarded route %s is not registered", pattern)
		}
	}
}

// everyPattern is every pattern Handler registers with every optional route and every route the guard mounts on.
func everyPattern(t *testing.T) []string {
	t.Helper()
	s := newConsoleSite(t, gated(newGate()), func(o *server.Options) {
		o.Syncs = &syncs.Service{}
		o.Door = &door.Door{Keys: keys.NewStore(""), Limiter: door.NewLimiter(), Callers: &callers.Verifier{}}
	})
	s.server.MountTickets(http.NotFoundHandler())
	s.server.MountCallbacks(http.NotFoundHandler())
	mountGuarded(s.server)
	for _, pattern := range []string{
		refs.Pattern, pusher.AuthPattern, broadcast.TicketPattern, broadcast.MessagePattern, mailconfirm.Prefix,
		peers.Pattern,
	} {
		s.server.Mount(pattern, http.NotFoundHandler())
	}
	return s.server.Patterns()
}

// askedOrRefused says a console person's guarded call was asked to step up, or, on a route the door keeps for the
// operator key alone, refused before it reached the gate.
func askedOrRefused(path string, got stepped) bool {
	if door.OperatorOnly(path) {
		return got.status == http.StatusForbidden
	}
	return got.status == http.StatusUnauthorized && got.code == stepup.CodeStepUpRequired && got.challenge != ""
}

// @obligation AC-28
func TestMountedRoutesAreGuardedTheSameWay(t *testing.T) {
	api := server.New(server.Options{StepUp: newGate()})
	done := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for name, h := range map[string]http.Handler{
		"deploy":   api.GuardAs(stepup.KindDeploy, "POST /api/deploys", done),
		"approver": api.GuardAs(stepup.KindApproverChange, "POST /api/approvers", done),
		"cloud":    api.GuardAs(stepup.KindCloudAccountChange, "POST /api/cloud-accounts", done),
		"unlisted": api.Guard("POST /api/unlisted", done),
	} {
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", nil))
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("%s refused a call carrying no console session: %d", name, recorder.Code)
		}
	}
}
