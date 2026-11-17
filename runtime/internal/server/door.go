package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *Server) now() time.Time {
	if s.options.Clock != nil {
		return s.options.Clock.Now()
	}
	return time.Now()
}

func (s *Server) callOf(r *http.Request) door.Call {
	return door.Call{
		Bearer: door.Bearer(r.Header.Get("Authorization")), Loopback: fromLoopback(r), Now: s.now(),
		Address: addressOf(r),
	}
}

// refuse answers a door refusal with its status, its sentence and the header that goes with it, and logs it by the
// key's name and the route, never the presented value.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, verdict door.Verdict) {
	switch verdict.Status {
	case http.StatusUnauthorized:
		w.Header().Set("WWW-Authenticate", cmp.Or(verdict.Challenge, "Bearer"))
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", strconv.Itoa(verdict.RetrySeconds()))
	}
	s.options.Logger.Info("a call was refused at the front door", slog.Int("status", verdict.Status),
		slog.String("route", r.Method+" "+r.URL.Path), slog.String("key", verdict.Key.Name),
		slog.Time("at", s.now()))
	writeSentence(w, verdict.Status, verdict.Sentence)
}

// front serves a routed http address, and answers noRoute for every other path.
func (s *Server) front(w http.ResponseWriter, r *http.Request) {
	route, routed := s.options.Entries.Table().HTTP(r.URL.Path)
	if !routed || r.Method != http.MethodPost {
		s.noRoute(w, r)
		return
	}
	verdict := s.options.Door.Admit(route, s.callOf(r))
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return
	}
	body, read := readBody(w, r)
	var input json.RawMessage
	if !read || !decodeData(w, body, &input) {
		return
	}
	var value any
	if len(input) > 0 {
		_ = json.Unmarshal(input, &value)
	}
	start := func() (string, error) {
		return s.startThrough(route, verdict.Actor, runRequest{Agent: route.Agent, Input: value})
	}
	key := r.Header.Get(door.IdempotencyKey)
	if key == "" {
		s.answerStarted(w, r, door.Answer{}, start)
		return
	}
	s.answerOnce(w, r, door.CallRepeat(verdict, route, door.Repeatable{Key: key, Body: body, Now: s.now()}), start)
}

// answerOnce starts a repeatable call through the door's repeats and answers it, or the refusal RepeatRefused gives.
func (s *Server) answerOnce(w http.ResponseWriter, r *http.Request, key door.RepeatKey, start func() (string, error)) {
	answer, err := s.options.Door.Repeats.Once(key, start)
	if status, sentence, refused := door.RepeatRefused(err, r.URL.Path); refused {
		writeSentence(w, status, sentence)
		return
	}
	if err != nil && answer.RunID != "" {
		s.options.Logger.Warn("a run started but its repeat record was not kept", slog.String("runId", answer.RunID),
			slog.Any("error", err))
		err = nil
	}
	s.answerStarted(w, r, answer, func() (string, error) { return answer.RunID, err })
}

// answerStarted answers 202 with the run id, marking a replay, or the start's error.
func (s *Server) answerStarted(
	w http.ResponseWriter, r *http.Request, answer door.Answer, start func() (string, error),
) {
	runID, err := start()
	if err != nil {
		s.writeStartError(w, r, err)
		return
	}
	if answer.Replayed {
		w.Header().Set(door.Replayed, "true")
	}
	if run, waited := s.waitFor(r, runID); waited {
		writeJSON(w, http.StatusOK, entrywait.Answer(run))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{runIDKey: runID})
}

// runIDKey names the run id in an answer that starts a run.
const runIDKey = "runId"

// waitFor holds a caller of a way in that sent Prefer: wait until its run finishes, within the cap, and gives the
// finished run. A webhook never waits: its vendor wants an answer at once.
func (s *Server) waitFor(r *http.Request, runID string) (store.Run, bool) {
	if s.waiter == nil || door.IsWebhookPath(r.URL.Path) {
		return store.Run{}, false
	}
	most, asked := s.waiter.Asked(r)
	if !asked {
		return store.Run{}, false
	}
	return s.waiter.Wait(r.Context(), runID, most)
}

// writeStartError answers a failed start: on a webhook an input the agent refuses is 422 naming the field path only.
func (s *Server) writeStartError(w http.ResponseWriter, r *http.Request, err error) {
	if !door.IsWebhookPath(r.URL.Path) || !errors.Is(err, engine.ErrInput) {
		s.writeError(w, r, err)
		return
	}
	_, problem, _ := strings.Cut(err.Error(), engine.ErrInput.Error()+": ")
	writeSentence(w, http.StatusUnprocessableEntity, door.InputRefused(problem))
}

// webhook serves POST /webhooks/<source>: the raw body is read once, the door verifies and counts it, reads the item
// a hint notice names, and a verified delivery with a new id starts its run as webhook:<source>, answered 202 once
// the run is accepted. A path with a route subscribed to events with .on starts a run per event instead.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	routes := s.options.Entries.Table().Webhooks(r.URL.Path)
	if len(routes) == 0 || routes[0].Signing == nil {
		s.noRoute(w, r)
		return
	}
	if slices.ContainsFunc(routes, door.Evented) {
		s.webhookEvents(w, r, routes)
		return
	}
	route := routes[0]
	body, read := readBody(w, r)
	if !read {
		return
	}
	delivery := door.Delivery{Route: route, Header: r.Header, Body: body, Now: s.now(), Env: s.options.Env, Request: r}
	got := s.options.Door.Receive(delivery)
	if got.Passed() && got.DeliveryID != "" {
		got = s.options.Door.Confirm(r.Context(), delivery, got)
	}
	if !got.Passed() {
		s.refuseDelivery(w, route, got)
		return
	}
	if got.DeliveryID == "" {
		writeJSON(w, http.StatusOK, got.Answer())
		return
	}
	repeat := door.DeliveryRepeat(route, door.Repeatable{Key: got.DeliveryID, Body: got.RepeatBody(body), Now: s.now()})
	s.answerOnce(w, r, repeat, func() (string, error) {
		return s.startThrough(route, door.WebhookActor(route), runRequest{Agent: route.Agent, Input: got.Input})
	})
}

// webhookEvents starts one run per planned event, each once by its own repeat key, and answers 202 with the run ids,
// 200 when none starts, or 503 so the sender resends when one could not start for a passing reason. An event that
// starts nothing is logged by its type and id.
func (s *Server) webhookEvents(w http.ResponseWriter, r *http.Request, routes []entries.Route) {
	body, read := readBody(w, r)
	if !read {
		return
	}
	plan := s.options.Door.ReceiveEvents(door.Delivery{
		Route: routes[0], Header: r.Header, Body: body, Now: s.now(), Env: s.options.Env, Request: r,
	}, routes)
	if !plan.Passed() {
		s.refuseDelivery(w, routes[0], plan.Received)
		return
	}
	started := s.options.Door.Repeats.StartAll(plan.Runs, func(run door.Planned) (string, error) {
		runID, err := s.startThrough(run.Route, door.WebhookActor(run.Route), runRequest{
			Agent: run.Route.Agent,
			Input: run.Input,
		})
		if errors.Is(err, engine.ErrInput) {
			return "", fmt.Errorf("%w: %w", door.ErrEventRefused, err)
		}
		return runID, err
	})
	s.logUnstarted(routes[0], append(plan.Skipped, started.Skipped...), started.Unkept)
	if started.Retry {
		writeSentence(w, http.StatusServiceUnavailable, door.Resend)
		return
	}
	if started.Replayed {
		w.Header().Set(door.Replayed, "true")
	}
	writeJSON(w, started.Status(), map[string][]string{"runIds": started.RunIDs})
}

// logUnstarted logs each event that started no run by its source, type, id and reason, and each run whose repeat
// record was not kept, never a field of the event.
func (s *Server) logUnstarted(route entries.Route, skipped []door.Skipped, unkept []string) {
	for _, one := range skipped {
		s.options.Logger.Info("a webhook event started no run", slog.String("source", route.Source),
			slog.String("type", one.Type), slog.String("id", one.ID), slog.String("reason", one.Why),
			slog.Time("at", s.now()))
	}
	for _, runID := range unkept {
		s.options.Logger.Warn("a run started but its repeat record was not kept", slog.String("runId", runID))
	}
}

// refuseDelivery answers a refused delivery and logs its reason and source only: never a header, signature or secret.
// A refused delivery writes no event.
func (s *Server) refuseDelivery(w http.ResponseWriter, route entries.Route, got door.Received) {
	if got.Status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", strconv.Itoa(got.RetrySeconds()))
	}
	s.options.Logger.Info("a webhook delivery was refused", slog.String("source", route.Source),
		slog.String("reason", got.Reason), slog.Int("status", got.Status), slog.Time("at", s.now()))
	writeSentence(w, got.Status, got.Sentence)
}

// startThrough is the one checked start every door uses: the route is the entry, the door's verdict the actor.
func (s *Server) startThrough(route entries.Route, actor events.Actor, req runRequest) (string, error) {
	return s.startPaired(startSpec{runRequest: req, entry: entryOf(route), actor: actor})
}

// NotRouted is the sentence for an agent no route reaches from outside. A caller reads it only past the key check.
const NotRouted = "This agent has no http or mcp route, so it cannot be started from outside. " +
	"Add a route for it in entries/ and build again."

type callerKey struct{}

// caller is who presented a valid key on an /api/ route.
type caller struct {
	verdict door.Verdict
}

// full says the caller passes every /api/ route: the dev key in fakes mode, or a key holding operator.
func (c caller) full() bool {
	return c.verdict.Dev || c.verdict.Key.Holds(keys.Operator)
}

// who names the caller for an audit record: the dev key, a signed-in person, or a key by its name.
func (c caller) who() string {
	if c.verdict.Dev {
		return "dev"
	}
	if c.verdict.Person != nil {
		return c.verdict.Person.Kind + ":" + c.verdict.Person.Name()
	}
	return "key:" + c.verdict.Key.Name
}

func callerOf(r *http.Request) caller {
	found, _ := r.Context().Value(callerKey{}).(caller)
	return found
}

// locked puts every /api/ route behind a key or a console session: no key or a wrong one is 401 on any guard, a
// session's change from another site is 403, and reload and workers need the dev key or operator.
func (s *Server) locked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		verdict := s.signedInOr(r, s.options.Door.Identify(s.callOf(r)))
		if !verdict.Passed() {
			s.refuse(w, r, verdict)
			return
		}
		who := caller{verdict: verdict}
		if door.OperatorOnly(r.URL.Path) && !who.full() {
			s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: verdict.Key})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, who)))
	})
}

// mayAgent says whether the caller may see and answer the runs of an agent: every one with full rights or as a
// signed-in approver, otherwise those it may start through one of the agent's http or mcp routes.
func (s *Server) mayAgent(who caller, agent string) bool {
	if who.full() || s.mapped(who.verdict.Person) {
		return true
	}
	return slices.ContainsFunc(s.options.Entries.Table().Callable(agent), who.verdict.MayRun)
}

// mayRun says whether the caller may see a run, by the run's agent. An unknown run passes, so it reads as not found.
func (s *Server) mayRun(who caller, runID string) bool {
	run, _, err := s.options.Store.LoadRun(runID)
	return err != nil || s.mayAgent(who, run.Agent)
}

// mayRead says whether the caller may read a run's output and status. An operator, the dev key and a mapped person
// read every run; any other caller reads only a run it started itself, of an agent it may run, so a run id alone shows
// nobody another caller's output.
func (s *Server) mayRead(who caller, run store.Run) bool {
	if who.full() || s.mapped(who.verdict.Person) {
		return true
	}
	return s.mayAgent(who, run.Agent) && run.Actor.OrNone() == who.verdict.Actor.OrNone()
}

// guardRead answers 403 and says false when the caller may not read the run. An unknown run passes, so it reads as
// not found.
func (s *Server) guardRead(w http.ResponseWriter, r *http.Request, runID string) bool {
	run, _, err := s.options.Store.LoadRun(runID)
	if err != nil || s.mayRead(callerOf(r), run) {
		return true
	}
	s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: callerOf(r).verdict.Key})
	return false
}

// guardRun answers 403 and says false when the caller may not see the run.
func (s *Server) guardRun(w http.ResponseWriter, r *http.Request, runID string) bool {
	if s.mayRun(callerOf(r), runID) {
		return true
	}
	s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: callerOf(r).verdict.Key})
	return false
}

// startByKey starts an agent through the first of its http or mcp routes that admits the caller's key.
func (s *Server) startByKey(w http.ResponseWriter, r *http.Request, req runRequest) (string, bool) {
	if _, err := s.options.Plans.Lookup(req.Agent); err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	routes := s.options.Entries.Table().Callable(req.Agent)
	if len(routes) == 0 {
		writeSentence(w, http.StatusForbidden, NotRouted)
		return "", false
	}
	var first door.Verdict
	for i, route := range routes {
		verdict := s.options.Door.Admit(route, s.callOf(r))
		if verdict.Passed() {
			runID, err := s.startThrough(route, verdict.Actor, req)
			if err != nil {
				s.writeError(w, r, err)
				return "", false
			}
			return runID, true
		}
		if i == 0 {
			first = verdict
		}
	}
	s.refuse(w, r, first)
	return "", false
}

func (s *Server) runOfApproval(id string) (string, error) {
	approval, err := s.options.Store.Approval(id)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the approval: %w", err)
	}
	return approval.RunID, nil
}
