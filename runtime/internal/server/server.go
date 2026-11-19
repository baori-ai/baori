// Package server is the guard's HTTP API. Handlers stay thin: they decode, call the engine or the store, and encode.
package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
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
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// maxBodySize bounds every JSON request body.
const maxBodySize = 1 << 20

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
	// Controls is Pause, Stop and Emergency stop and their API. Nil serves no controls.
	Controls *controls.Service
}

// Server holds what the handlers need.
type Server struct {
	options Options
	pair    swapLock
	waiter  *entrywait.Waiter
	tickets http.Handler
	// callbacks takes the model providers' webhooks, at callback.Path<connection>.
	callbacks http.Handler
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
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /assets/", s.asset)
	mux.HandleFunc("GET /api/agents", s.agents)
	mux.HandleFunc("GET /api/agents/{agent}", s.agent)
	mux.HandleFunc("POST /api/reload", s.reload)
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
	mux.HandleFunc("POST /api/events", s.deliverEvent)
	mux.HandleFunc("GET /api/outbox", s.outbox)
	mux.HandleFunc("POST /mcp", s.mcpHandler())
	mux.HandleFunc("POST /webhooks/{source}", s.webhook)
	mux.HandleFunc("GET /webhooks/{source}", s.subscribe)
	mux.HandleFunc("POST /webhooks/{connection}/answers", s.answers)
	mux.HandleFunc("POST /api/channels/{connection}/press", s.press)
	s.mounts(mux)
	mux.HandleFunc("/", s.front)
	return s.protect(refuseLeaving(s.locked(mux)))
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

func (s *Server) outbox(w http.ResponseWriter, r *http.Request) {
	all, err := s.options.Store.Outbox()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	messages := slices.DeleteFunc(all, func(m store.Message) bool { return !s.mayRun(callerOf(r), m.RunID) })
	writeJSON(w, http.StatusOK, map[string]any{"messages": messages})
}

type eventRequest struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	RunID   string `json:"runId"`
	Payload any    `json:"payload"`
}

func (s *Server) deliverEvent(w http.ResponseWriter, r *http.Request) {
	if !fromLoopback(r) {
		writeSentence(w, http.StatusForbidden, "outside events are accepted from this machine only")
		return
	}
	var req eventRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Name == "" {
		writeSentence(w, http.StatusBadRequest, "an event needs a name")
		return
	}
	if req.RunID == "" && !callerOf(r).full() || req.RunID != "" && !s.guardRun(w, r, req.RunID) {
		if req.RunID == "" {
			writeSentence(w, http.StatusForbidden, door.NotForKey)
		}
		return
	}
	delivered, err := s.options.Engine.Deliver(engine.Delivery{
		Event: req.Name, Source: req.Source, RunID: req.RunID, Payload: req.Payload,
	})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, delivered)
}

// fromLoopback judges the connection itself; Host and X-Forwarded-For are for anyone to write.
func fromLoopback(r *http.Request) bool {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && address.Addr().Unmap().IsLoopback()
}

// readBody reads a body once, refusing it before it is buffered whole when it is over the size cap.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err != nil {
		writeSentence(w, http.StatusBadRequest, fmt.Sprintf("the request body is over %d bytes", maxBodySize))
		return nil, false
	}
	return data, true
}

// decodeBody reads a size-limited body strictly and answers 400 itself when it cannot.
func decodeBody(w http.ResponseWriter, r *http.Request, into any) bool {
	data, ok := readBody(w, r)
	return ok && decodeData(w, data, into)
}

// decodeData decodes a body already read, strictly, and answers 400 itself when it cannot.
func decodeData(w http.ResponseWriter, data []byte, into any) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeSentence(w, http.StatusBadRequest, "the request body does not match this endpoint: "+err.Error())
		return false
	}
	if dec.More() {
		writeSentence(w, http.StatusBadRequest, "the request body has something after its JSON")
		return false
	}
	return true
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
	writeSentence(w, status, ruleOf(err))
}

// ruleOf is what a person reads: an answer's broken rule with the engine's prefix and the approval's id taken off, as
// they say where the error came from and not what to do. Every other error reads as it is.
func ruleOf(err error) string {
	rules := []error{
		engine.ErrRaise, store.ErrRaised, store.ErrNotChangeable, store.ErrNoSuchSlot, store.ErrStaleRevision,
		store.ErrAlreadyAnswered, approvers.ErrIneligible, approvers.ErrStarter,
	}
	text := err.Error()
	for _, rule := range rules {
		if at := strings.Index(text, rule.Error()); at >= 0 && errors.Is(err, rule) {
			return text[at:]
		}
	}
	return text
}
