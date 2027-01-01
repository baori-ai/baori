// Package server is the guard's HTTP API. Handlers stay thin: they decode, call the engine or the store, and encode.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server/guarded"
	"github.com/baori-ai/baori/runtime/internal/server/waking"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// maxBodySize bounds every JSON request body.
const maxBodySize = 1 << 20

// SignIns is the guard's hosted sign-in as a guard mounts it: the pages a person opens, and the owner's commands.
type SignIns interface {
	Handler() http.Handler
	Owner(caller signin.Caller) http.Handler
}

// Options wires a server.
type Options struct {
	Engine *engine.Engine
	Store  store.Store
	Hub    *events.Hub
	Plans  *Plans
	Logger *slog.Logger
	// AllowRemote lets a request through with a Host that is not loopback.
	AllowRemote bool
	// View is the built bundle served at GET /, read from disk so test:go needs no build. Nil means it is not built.
	View fs.FS
	// PaneOrigin is Egret's product origin, the one origin the framed console pane allows to frame it; full pages keep
	// frame-ancestors none and X-Frame-Options DENY. An empty origin serves the pane framed by nobody.
	PaneOrigin string
	// Mode is the mode this guard runs in, reported so the view can state a run's reach before any run.
	Mode string
	// ModelsLive says AI steps call their models, reported so the view states it instead of the fakes badge.
	ModelsLive bool
	// Samples is the folder of sample inputs a dev guard was given, one <agent>.json each. Nil means none.
	Samples fs.FS
	// NewWorker makes the client of a worker a swap names.
	NewWorker func(address string) engine.Worker
	// Entries is the routes the guard serves, swapped together with the plans. Nil routes nothing.
	Entries *entries.Source
	// Door checks keys and rate limits. Nil holds no named key, and the dev key in fakes mode only.
	Door *door.Door
	// Clock is the time the door judges expiry and windows by. Nil reads the system clock.
	Clock engine.Clock
	// Env reads a webhook's signing secret from the guard's environment by its key name. Nil reads the process.
	Env func(string) string
	// Answers takes the signed answers of approval channels. Nil serves no answers route.
	Answers *channels.Desk
	// Subjects shows and erases a subject. Nil serves no subjects route.
	Subjects *subjects.Service
	// Notes keeps the agent's own NOTES.md in its run's folder. Nil serves no notes route.
	Notes interface {
		KeepNotes(ctx context.Context, runID, text string) error
	}
	// Syncs plans and applies knowledge syncs. Nil serves no sync route.
	Syncs *syncs.Service
	// Reach is the connector tools a live run calls and the hosts each reaches, listed with the agents in live mode.
	Reach []Reach
	// SignIns serves the connection sign-in pages and the owner's sign-in routes. Nil serves neither.
	SignIns SignIns
	// Console is the console's own sign-in, whose session answers approvals as a person. Nil holds no session.
	Console *console.Service
	// Approvers maps a signed-in person to the identity an approval slot names. The zero value maps nobody.
	Approvers approvers.File
	// WaitCap is the longest a caller sending Prefer: wait is held for its run's output: 30 seconds when zero, 60 at
	// most. WaitLimit is how many callers may wait at once; zero takes the default.
	WaitCap   time.Duration
	WaitLimit int
	// Awake waits for a run database that pauses when idle, before a call that needs it. Nil is one that never sleeps.
	Awake waking.Awake
	// Controls is Pause, Stop and Emergency stop and their API. Nil serves no controls.
	Controls *controls.Service
	// Broadcast publishes live updates beside the built-in SSE. Nil means the built-in SSE only.
	Broadcast stream.Broadcaster
	// StepUp is the step-up gate every guarded route meets for a console person. Nil guards nothing.
	StepUp *stepup.Gate
}

// Server holds what the handlers need.
type Server struct {
	options Options
	pair    swapLock
	waiter  *entrywait.Waiter
	tickets http.Handler
	// callbacks takes the model providers' webhooks, at callback.Path<connection>.
	callbacks http.Handler
	// mounted is what Mount registered, in order, served by Handler before the front door.
	mounted []mounted
	// registered is told each pattern Handler serves, so a test can list every route. Nil tells nothing.
	registered func(pattern string)
}

// Mount serves h at a Go 1.22 ServeMux pattern behind the same layers as every route. It is called before Handler, and
// Handler panics when two mounts name the same pattern.
func (s *Server) Mount(pattern string, h http.Handler) {
	s.mounted = append(s.mounted, mounted{pattern: pattern, handler: h})
}

// FrontDoor is the front door that serves routed http addresses, wrapped in the protect, refuseLeaving and locked
// layers every other route has, so a mounted handler can land a verified call on it.
func (s *Server) FrontDoor() http.Handler {
	return s.protect(refuseLeaving(s.locked(http.HandlerFunc(s.front))))
}

// Guard wraps the handler of a guarded route pattern with the step-up gate, so a console person confirms each guarded
// action on it; a pattern not in the guarded table is wrapped as always a production change. Z wraps the deploy,
// approver and cloud account routes it mounts the same way.
func (s *Server) Guard(pattern string, h http.Handler) http.Handler {
	route, found := guarded.Find(pattern)
	if !found {
		route = guarded.Route{Pattern: pattern, Kind: guarded.Always(stepup.KindProductionChange), Target: guarded.Path}
	}
	return guarded.Wrap(s.options.StepUp, route, consolePerson, h)
}

// GuardAs wraps a mounted handler with the step-up gate for one kind, every call on it a guarded action.
func (s *Server) GuardAs(kind stepup.Kind, pattern string, h http.Handler) http.Handler {
	route := guarded.Route{Pattern: pattern, Kind: guarded.Always(kind), Target: guarded.Path}
	return guarded.Wrap(s.options.StepUp, route, consolePerson, h)
}

// consolePerson is the console person the door verified a call as, with when and how they signed in, or the name of
// the key a call carries instead.
func consolePerson(r *http.Request) (stepup.Signed, bool, string) {
	who := callerOf(r)
	person := who.verdict.Person
	if person == nil {
		return stepup.Signed{}, false, who.who()
	}
	return stepup.Signed{Person: person.Name(), AuthTime: person.AuthTime, AMR: person.AMR}, true, ""
}

// SignedIn is the console person the door verified a call to a mounted /api/ route as. A call that carries an API key,
// the dev key included, has no person and says false, so a route that only a person may use refuses it.
func (s *Server) SignedIn(r *http.Request) (callers.Person, bool) {
	person := callerOf(r).verdict.Person
	if person == nil {
		return callers.Person{}, false
	}
	return *person, true
}

// MountTickets serves the answers of slow tool tickets at /tickets/, public and rate limited per caller address.
func (s *Server) MountTickets(answers http.Handler) {
	s.tickets = answers
}

// MountCallbacks serves the model webhooks of callback steps, public, signed by the provider and rate limited per
// caller address.
func (s *Server) MountCallbacks(webhooks http.Handler) {
	s.callbacks = webhooks
}

// New returns a server.
func New(options Options) *Server {
	if options.Entries == nil {
		options.Entries = entries.NewSource("")
	}
	if options.Door == nil {
		options.Door = &door.Door{
			Keys: keys.NewStore(""), Limiter: door.NewLimiter(), Live: options.Mode == engine.ModeLive,
		}
	}
	if options.Door.Repeats == nil {
		options.Door.Repeats = door.NewRepeats(options.Store)
	}
	if options.Env == nil {
		options.Env = os.Getenv
	}
	return &Server{options: options, waiter: waiterOf(options)}
}

// Handler serves the API of design section 4.5.
func (s *Server) Handler() http.Handler {
	mux := routeMux{ServeMux: http.NewServeMux(), registered: s.registered}
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET "+PanePath, s.pane)
	mux.HandleFunc("GET /assets/", s.asset)
	mux.HandleFunc("GET /api/agents", s.agents)
	mux.HandleFunc("GET /api/agents/{agent}", s.agent)
	mux.Handle(guarded.PatternReload, s.Guard(guarded.PatternReload, http.HandlerFunc(s.reload)))
	mux.HandleFunc("GET /api/workers", s.workers)
	mux.HandleFunc("GET /api/runs", s.runs)
	mux.HandleFunc("POST /api/runs", s.startRun)
	mux.HandleFunc("GET /api/runs/codes", s.runCodes)
	mux.HandleFunc("GET /api/runs/{id}", s.readRun)
	mux.HandleFunc("GET /api/runs/{id}/events", s.streamEvents)
	mux.HandleFunc("GET /api/approvals", s.approvals)
	mux.HandleFunc("POST /api/approvals/{id}", s.answerApproval)
	mux.HandleFunc("GET /api/parked", s.parked)
	mux.HandleFunc("POST /api/parked/{id}", s.settleParked)
	mux.HandleFunc("POST /api/runs/{id}/budget", s.answerBudget)
	mux.HandleFunc("PUT /api/runs/{id}/notes", s.keepNotes)
	mux.HandleFunc("POST /api/events", s.deliverEvent)
	mux.HandleFunc("GET /api/outbox", s.outbox)
	mux.HandleFunc("POST /mcp", s.mcpHandler())
	mux.HandleFunc("POST /webhooks/{source}", s.webhook)
	mux.HandleFunc("GET /webhooks/{source}", s.subscribe)
	mux.HandleFunc("POST /webhooks/{connection}/answers", s.answers)
	mux.HandleFunc("POST /api/channels/{connection}/press", s.press)
	s.mounts(mux)
	s.mountAll(mux)
	mux.HandleFunc("/", s.front)
	return waking.Arrived(s.protect(refuseLeaving(s.locked(mux.ServeMux))), s.now)
}

// routeMux is the mux Handler serves on, telling registered of each pattern it is given.
type routeMux struct {
	*http.ServeMux
	registered func(pattern string)
}

func (m routeMux) Handle(pattern string, h http.Handler) {
	if m.registered != nil {
		m.registered(pattern)
	}
	m.ServeMux.Handle(pattern, h)
}

func (m routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(h))
}

// subscribe answers a sender's one-time subscribe check on a webhook path with its challenge as plain text, and every
// other GET as no route, so a wrong token learns nothing. Each check spends a token of the route's bucket first, so
// wrong tokens are throttled as deliveries are.
func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	routes := s.options.Entries.Table().Webhooks(r.URL.Path)
	if len(routes) == 0 {
		s.noRoute(w, r)
		return
	}
	challenge, over := s.options.Door.SubscribeCheck(routes[0], r.URL.Query(), s.options.Env, s.now())
	if !over.Passed() {
		s.refuseDelivery(w, routes[0], over)
		return
	}
	if challenge == "" {
		s.noRoute(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(challenge)) //nolint:gosec // a plain word checked by the door, sent as nosniff text
}

func (s *Server) noRoute(w http.ResponseWriter, r *http.Request) {
	writeSentence(w, http.StatusNotFound, fmt.Sprintf("there is no %s %s on this guard", r.Method, r.URL.Path))
}

func (s *Server) agents(w http.ResponseWriter, _ *http.Request) {
	listing := map[string]any{
		"agents": s.options.Plans.Agents(), "mode": s.options.Mode, "allowRemote": s.options.AllowRemote,
	}
	if s.options.ModelsLive {
		listing["models"] = "live"
	}
	if s.options.Mode == engine.ModeLive && len(s.options.Reach) > 0 {
		listing["reach"] = s.options.Reach
	}
	writeJSON(w, http.StatusOK, listing)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeSentence answers with the sentence a person reads and, in pairs, any field beside it.
func writeSentence(w http.ResponseWriter, status int, sentence string, more ...string) {
	body := map[string]string{"error": sentence}
	for at := 0; at+1 < len(more); at += 2 {
		body[more[at]] = more[at+1]
	}
	writeJSON(w, status, body)
}

// retryAfter is the seconds a caller refused by a control waits before it tries again.
const retryAfter = "60"

func statusOf(err error) int {
	statuses := []struct {
		target error
		status int
	}{
		{store.ErrNotFound, http.StatusNotFound},
		{ErrUnknownAgent, http.StatusNotFound},
		{store.ErrAlreadyAnswered, http.StatusConflict},
		{store.ErrApprovalExpired, http.StatusConflict},
		{store.ErrStaleRevision, http.StatusConflict},
		{store.ErrSettled, http.StatusConflict},
		{engine.ErrNotParked, http.StatusConflict},
		{engine.ErrMovedOn, http.StatusConflict},
		{approvers.ErrIneligible, http.StatusForbidden},
		{approvers.ErrStarter, http.StatusForbidden},
		{engine.ErrReconfirm, http.StatusForbidden},
		{engine.ErrRaise, http.StatusBadRequest},
		{engine.ErrFinish, http.StatusBadRequest},
		{store.ErrNoSuchSlot, http.StatusBadRequest},
		{store.ErrNotChangeable, http.StatusBadRequest},
		{store.ErrRaised, http.StatusBadRequest},
		{engine.ErrInput, http.StatusBadRequest},
		{answering.ErrSettleOutput, http.StatusBadRequest},
		{engine.ErrRefused, http.StatusUnprocessableEntity},
		{control.ErrControlled, http.StatusServiceUnavailable},
		{plan.ErrVersion, http.StatusUnprocessableEntity},
		{plan.ErrInvalid, http.StatusUnprocessableEntity},
		{ErrDuplicateAgent, http.StatusUnprocessableEntity},
		{entries.ErrInvalid, http.StatusUnprocessableEntity},
		{store.ErrHeldFull, http.StatusServiceUnavailable},
	}
	for _, candidate := range statuses {
		if errors.Is(err, candidate.target) {
			return candidate.status
		}
	}
	return http.StatusInternalServerError
}

// writeError answers an error with its status and sentence. A plan the guard will not run, such as one that needs a key
// nobody set, carries the code plan_refused beside it: no agent ran.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := statusOf(err)
	if status == http.StatusInternalServerError {
		s.options.Logger.Error("a request failed", slog.String("path", r.URL.Path), slog.Any("error", err))
	}
	if errors.Is(err, control.ErrControlled) || errors.Is(err, store.ErrHeldFull) {
		w.Header().Set("Retry-After", retryAfter)
	}
	if errors.Is(err, engine.ErrReconfirm) && s.options.Console != nil {
		writeSentence(w, status, err.Error(), "signIn", console.StartPath+"?fresh=1")
		return
	}
	if errors.Is(err, engine.ErrRefused) || errors.Is(err, plan.ErrVersion) || errors.Is(err, plan.ErrInvalid) {
		writeSentence(w, status, ruleOf(err), "code", "plan_refused")
		return
	}
	writeSentence(w, status, ruleOf(err))
}

// ruleOf is what a person reads: an answer's broken rule with the engine's prefix and the approval's id taken off, as
// they say where the error came from and not what to do. Every other error reads as it is.
func ruleOf(err error) string {
	rules := []error{
		engine.ErrRaise, engine.ErrFinish, store.ErrRaised, store.ErrNotChangeable, store.ErrNoSuchSlot,
		store.ErrStaleRevision, store.ErrAlreadyAnswered, approvers.ErrIneligible, approvers.ErrStarter,
	}
	text := err.Error()
	for _, rule := range rules {
		if at := strings.Index(text, rule.Error()); at >= 0 && errors.Is(err, rule) {
			return text[at:]
		}
	}
	return text
}
