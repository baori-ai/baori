package phasehwire

import (
	"errors"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/brain/board"
	"github.com/baori-ai/baori/runtime/internal/brain/inputs"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
	"github.com/baori-ai/baori/runtime/internal/learning/inbox"
	momoswitch "github.com/baori-ai/baori/runtime/internal/learning/switch"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// PatternShipped is the Jira webhook a ticket connection posts its status changes to, the shipped signal.
const PatternShipped = "POST /api/learning/shipped/{connection}"

// errNoTeach refuses a correction when the guard cannot start Momo's teach entry.
var errNoTeach = errors.New("the teach entry of Momo is not loaded in this guard")

// Mounting is what the routes need from the running guard: the webhook door, the routes, the front desk, the
// environment, the guard's version, and its engine, plans and engine options, which Momo's teach entry and every
// replay run on.
type Mounting struct {
	Receiver inputs.Receiver
	Route    func(connection string) (entries.Route, bool)
	Desk     frontdesk.Desk
	Env      func(string) string
	Version  string
	Running  Running
}

// Mount mounts every phase H route on the server, the guarded ones through its step-up gate.
func (w *Wired) Mount(api *server.Server, m Mounting) {
	for pattern, h := range w.Routes(m) {
		api.Mount(pattern, gated(api, pattern, h))
	}
}

// gated puts the step-up gate in front of a guarded route: teach, undo, off and the Momo switch.
func gated(api *server.Server, pattern string, h http.Handler) http.Handler {
	switch pattern {
	case inbox.PatternTeach:
		return api.GuardAs(stepup.KindProductionChange, pattern, h)
	case inbox.PatternUndo, inbox.PatternOff, momoswitch.PatternSwitch:
		return api.Guard(pattern, h)
	default:
		return h
	}
}

// Routes gives the handler of every phase H route by its pattern, before any step-up gate: a guarded one acts as the
// person the gate in front of it signed in.
func (w *Wired) Routes(m Mounting) map[string]http.Handler {
	w.running.Store(&m.Running)
	learned := inbox.Handler(inbox.Deps{
		Layer: w.Layer, Versions: w.Versions, Switches: w.momo.switches, Tally: inbox.SQLTally{DB: w.d.DB, Q: w.d.Q},
		Teach: teachStore{learntable.Teach{D: w.d}}, Starter: teacher{w}, Clock: w.in.Clock, IDs: w.in.IDs,
		Agents: w.agentNames, Tenant: w.tenantOf,
	})
	briefs := brief.Handler(brief.Deps{
		Lessons: w.momo.lessons, Cases: w.momo.cases, Answers: w.momo.answerer, Tickets: w.momo.outbox,
		Reports: w.momo.reports, Now: w.in.Clock, Tenant: w.tenantOf,
	})
	setup := momoswitch.Handler(w.momo.sw, momoswitch.Console{Who: signedIn, Tenant: w.tenantOf})
	routes := map[string]http.Handler{
		brief.PatternBrief: briefs, brief.PatternReport: briefs, momoswitch.PatternSetup: setup,
		momoswitch.PatternSwitch: setup, PatternShipped: w.shipped(m),
		inputs.Pattern: inputs.Handler(inputs.Deps{
			Receiver: m.Receiver, Route: m.Route, Settings: w.in.Brain, Picture: w.picture.picture, Desk: m.Desk,
			Tenant: w.tenantOf(nil), Env: m.Env, Now: w.in.Clock,
		}),
	}
	for _, pattern := range inbox.Patterns() {
		routes[pattern] = learned
	}
	seen := board.Handler(board.Deps{
		Picture: w.picture.picture, Settings: w.in.Brain, Tenant: w.tenantOf, Now: w.in.Clock, Version: m.Version,
		Installed: len(w.in.Brain.Kinds) > 0,
	})
	for _, pattern := range board.Patterns() {
		routes[pattern] = seen
	}
	return routes
}

// signedIn is the person a step-up gate or a console session signed in.
func signedIn(r *http.Request) (string, bool) {
	signed, ok := stepup.SignedFrom(r.Context())
	return signed.Person, ok
}

// shipped serves the Jira webhook of the ticket connection: the delivery passes the door's signature check and
// delivery id de-duplication first, then a done transition marks its lesson shipped once.
func (w *Wired) shipped(m Mounting) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		connection := r.PathValue("connection")
		route, routed := m.Route(connection)
		if !routed || connection != ticketConnection(w.in.Learning) {
			http.Error(rw, "no ticket connection of that name posts here", http.StatusNotFound)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, inputs.MaxBody))
		if err != nil {
			http.Error(rw, "the delivery is too large", http.StatusRequestEntityTooLarge)
			return
		}
		received := m.Receiver.Receive(deliveryOf(route, r, body, w.in.now(), m.Env))
		if !received.Passed() {
			http.Error(rw, received.Sentence, received.Status)
			return
		}
		if _, err := w.momo.hook.Receive(r.Context(), w.tenantOf(r), body); err != nil {
			http.Error(rw, "the delivery could not be read", http.StatusBadRequest)
			return
		}
		rw.WriteHeader(http.StatusAccepted)
	})
}
