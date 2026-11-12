package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *Server) now() time.Time {
	if s.options.Clock != nil {
		return s.options.Clock.Now()
	}
	return time.Now()
}

func (s *Server) callOf(r *http.Request) door.Call {
	return door.Call{Bearer: door.Bearer(r.Header.Get("Authorization")), Loopback: fromLoopback(r), Now: s.now()}
}

// refuse answers a door refusal with its status, its sentence and the header that goes with it, and logs it by the
// key's name and the route, never the presented value.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, verdict door.Verdict) {
	switch verdict.Status {
	case http.StatusUnauthorized:
		w.Header().Set("WWW-Authenticate", "Bearer")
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

// answerOnce starts a repeatable call through the door's repeats and answers it, 422 when its key was used for another
// body.
func (s *Server) answerOnce(w http.ResponseWriter, r *http.Request, key door.RepeatKey, start func() (string, error)) {
	answer, err := s.options.Door.Repeats.Once(key, start)
	if errors.Is(err, door.ErrOtherBody) {
		writeSentence(w, http.StatusUnprocessableEntity, door.OtherBody(r.URL.Path))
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
	writeJSON(w, http.StatusAccepted, map[string]string{"runId": runID})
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

// webhook serves POST /webhooks/<source>: the raw body is read once, the door verifies and counts it, and a verified
// delivery with a new id starts its run as webhook:<source>, answered 202 once the run is accepted.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	route, routed := s.options.Entries.Table().Webhook(r.URL.Path)
	if !routed || route.Signing == nil {
		s.noRoute(w, r)
		return
	}
	body, read := readBody(w, r)
	if !read {
		return
	}
	got := s.options.Door.Receive(door.Delivery{
		Route: route, Header: r.Header, Body: body, Now: s.now(), Env: s.options.Env,
	})
	if !got.Passed() {
		s.refuseDelivery(w, route, got)
		return
	}
	if got.DeliveryID == "" {
		writeJSON(w, http.StatusOK, map[string]string{"challenge": got.Challenge})
		return
	}
	repeat := door.DeliveryRepeat(route, door.Repeatable{Key: got.DeliveryID, Body: body, Now: s.now()})
	s.answerOnce(w, r, repeat, func() (string, error) {
		return s.startThrough(route, door.WebhookActor(route), runRequest{Agent: route.Agent, Input: got.Input})
	})
}

// answers takes a signed answer of an approval channel. The signature and timestamp are checked over the raw body
// before anything reads it; a refused one is answered with no engine call, no event and no reply.
func (s *Server) answers(w http.ResponseWriter, r *http.Request) {
	connection := r.PathValue("connection")
	if s.options.Answers == nil {
		s.noRoute(w, r)
		return
	}
	signed, secret, known := s.options.Answers.Verification(connection)
	if !known {
		s.noRoute(w, r)
		return
	}
	body, read := readBody(w, r)
	if !read {
		return
	}
	route := entries.Route{Source: connection + "/answers", Signing: &entries.Signing{
		Scheme: signed.Scheme, Connection: connection, Secret: signed.Secret,
	}}
	got := s.options.Door.Verify(door.Delivery{
		Route: route, Header: r.Header, Body: body, Now: s.now(), Env: func(string) string { return secret },
	})
	if !got.Passed() {
		s.refuseDelivery(w, route, got)
		return
	}
	s.options.Answers.Answer(w, connection, body)
}

// pressRequest is a press of a card the fakes play, as a person would make it in the channel.
type pressRequest struct {
	Approval string            `json:"approvalId"`
	Revision int               `json:"revision"`
	User     string            `json:"user"`
	Action   string            `json:"action"`
	Change   map[string]string `json:"change"`
}

// press plays a press of a card on fakes: the channel's fake signs it with the fake secret, and it goes through the
// same answers entry as one from the channel. A live guard has no such route.
func (s *Server) press(w http.ResponseWriter, r *http.Request) {
	var req pressRequest
	if !decodeBody(w, r, &req) {
		return
	}
	connection := r.PathValue("connection")
	if s.options.Answers == nil || s.options.Mode == engine.ModeLive {
		s.noRoute(w, r)
		return
	}
	header, body, played := s.options.Answers.Fixture(connection, channels.Press{
		Kind: req.Action, User: req.User, Approval: req.Approval, Revision: req.Revision, Change: req.Change,
		Trigger: "fake-trigger",
	})
	if !played {
		s.noRoute(w, r)
		return
	}
	inner := r.Clone(r.Context())
	inner.Header, inner.Body = header, io.NopCloser(bytes.NewReader(body))
	inner.SetPathValue("connection", connection)
	s.answers(w, inner)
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

func callerOf(r *http.Request) caller {
	found, _ := r.Context().Value(callerKey{}).(caller)
	return found
}

// locked puts every /api/ route behind a key: no key or a wrong one is 401 on any guard, and reload and workers need
// the dev key or operator.
func (s *Server) locked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		verdict := s.options.Door.Identify(s.callOf(r))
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

// mayAgent says whether the caller may see and answer the runs of an agent: every one with full rights, otherwise
// those it may start through one of the agent's http or mcp routes.
func (s *Server) mayAgent(who caller, agent string) bool {
	if who.full() {
		return true
	}
	return slices.ContainsFunc(s.options.Entries.Table().Callable(agent), who.verdict.MayRun)
}

// mayRun says whether the caller may see a run, by the run's agent. An unknown run passes, so it reads as not found.
func (s *Server) mayRun(who caller, runID string) bool {
	run, _, err := s.options.Store.LoadRun(runID)
	return err != nil || s.mayAgent(who, run.Agent)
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

// guardVersion is what the MCP server says it is.
const guardVersion = "0.1.0"

func (s *Server) mcpHandler() http.HandlerFunc {
	return mcp.Handler(mcp.Backend{List: s.mcpTools, Start: s.mcpStart}, guardVersion)
}

// mcpCaller decides who lists or calls: a key that passes, or no key from this machine, which sees public routes.
func (s *Server) mcpCaller(w http.ResponseWriter, r *http.Request) (door.Verdict, bool) {
	call := s.callOf(r)
	if call.Bearer == "" && call.Loopback {
		return door.Verdict{}, true
	}
	verdict := s.options.Door.Identify(call)
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return verdict, false
	}
	return verdict, true
}

// mcpTools lists exactly the agents routed mcp that the caller may run.
func (s *Server) mcpTools(w http.ResponseWriter, r *http.Request) ([]mcp.Tool, bool) {
	verdict, ok := s.mcpCaller(w, r)
	if !ok {
		return nil, false
	}
	var tools []mcp.Tool
	for _, route := range s.options.Entries.Table().OfKind(entries.KindMCP) {
		p, err := s.options.Plans.Lookup(route.Agent)
		if err != nil || !verdict.MayList(route) {
			continue
		}
		schema := p.Input
		if len(schema) == 0 {
			schema = []byte(`{"type":"object"}`)
		}
		tools = append(tools, mcp.Tool{Name: route.Agent, Description: p.Title, InputSchema: schema})
	}
	return tools, true
}

// unknownTool answers a tool no route names as the door answers a tool the caller may not call, so a call cannot
// learn which tools exist: no key from this machine is 401, a key is 403.
func (s *Server) unknownTool(r *http.Request) door.Verdict {
	if door.Bearer(r.Header.Get("Authorization")) == "" {
		return door.Verdict{Status: http.StatusUnauthorized, Sentence: door.NoKey}
	}
	verdict := s.options.Door.Identify(s.callOf(r))
	return door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: verdict.Key}
}

// mcpStart checks a call against the key's permission on the named agent, never trusting that it was listed.
func (s *Server) mcpStart(w http.ResponseWriter, r *http.Request, name string, input any) (string, bool) {
	if _, ok := s.mcpCaller(w, r); !ok {
		return "", false
	}
	route, routed := s.options.Entries.Table().MCP(name)
	if !routed {
		s.refuse(w, r, s.unknownTool(r))
		return "", false
	}
	verdict := s.options.Door.Admit(route, s.callOf(r))
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return "", false
	}
	runID, err := s.startThrough(route, verdict.Actor, runRequest{Agent: name, Input: input})
	if err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	return runID, true
}
