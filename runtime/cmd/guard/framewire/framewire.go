// Package framewire wires what the guard serves for Egret and the live-update drivers: the step-up gate and the
// Egret issuer of the console sign-in, the broadcaster beside the built-in SSE, the event references, the email
// approval confirm page and the calls between agents. Each is read from the guard's environment and is off when its
// settings are not set, so a guard with none of them serves exactly what it served before.
package framewire

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
	"github.com/baori-ai/baori/runtime/internal/stream/refs"
)

// Store is what the wiring reads from the run database: one approval, and a run's events from a seq on.
type Store interface {
	mailconfirm.Approvals
	pages.Reader
}

// Inputs is what the guard already built that the wiring hands on.
type Inputs struct {
	// Env reads a setting or a secret by its key, through the guard's secrets reader.
	Env    func(string) string
	Now    func() time.Time
	Logger *slog.Logger
	Store  Store
	Hub    *events.Hub
	// Answers is the engine's one answer path for a verified person.
	Answers mailconfirm.Answerer
	People  answering.Directory
	// Gate is the step-up gate of the console sign-in. Nil leaves high-risk email answers on the passkey sentence.
	Gate *stepup.Gate
	// Spent is the run database's store of used email links every guard replica shares. Nil keeps them in this
	// process, for a guard whose store is in memory and so runs alone.
	Spent mailconfirm.Spent
	// Tokens holds tokens.css of @baori/tokens for the confirm page. Nil serves the page's own fallback.
	Tokens fs.FS
	// Fence gives the fenced network one named outside address is reached through. Nil reaches no outside address.
	Fence func(name, address string) http.RoundTripper
	// Peers is the calls between agents the guard already read with NewPeers, shared with its outbound seam. Nil reads
	// them here.
	Peers *Peers
	// TestEnv is the test environment the guard enforces, whose send-to-me route is mounted. Nil mounts none.
	TestEnv *TestEnv
	// Secrets gives every secret value the guard's secrets reader holds, withheld from the run log. Nil withholds
	// secret fields by name only.
	Secrets func() []string
	// Context ends the run log's recorder and sweep. Nil runs them for the life of the process.
	Context context.Context
}

// Server is the guard's API as the wiring mounts on it.
type Server interface {
	Mount(pattern string, h http.Handler)
	FrontDoor() http.Handler
	MayReadRun(r *http.Request, runID string) bool
	// SignedIn is the console person a call is signed in as; false for a call that carries a key instead.
	SignedIn(r *http.Request) (callers.Person, bool)
}

// Wired is what the guard is given besides its own options: the broadcaster for server.Options.Broadcast, and the
// routes to mount once the server is made.
type Wired struct {
	Broadcast stream.Broadcaster
	routes    []route
}

type route struct {
	pattern string
	handler func(Server) http.Handler
}

// Build reads every setting and builds what is configured. A setting given but broken is an error, so a guard never
// starts with half of a feature it was told to serve.
func Build(in Inputs) (Wired, error) {
	if in.Logger == nil {
		in.Logger = slog.New(slog.DiscardHandler)
	}
	w := Wired{}
	w.routes = append(w.routes, route{refs.Pattern, func(s Server) http.Handler {
		return refs.Handler(in.Hub.Refs(), s.MayReadRun)
	}})
	broadcast, mounts, err := broadcasterOf(in)
	w.Broadcast, w.routes = broadcast, append(w.routes, mounts...)
	mail, mailErr := mailOf(in)
	peers, peersErr := peersOf(in)
	w.routes = append(append(append(w.routes, mail...), peers...), in.TestEnv.routes()...)
	return w, errors.Join(err, mailErr, peersErr, runLogOf(in))
}

// Mount serves every built route on the server, before its Handler is made.
func (w Wired) Mount(s Server) {
	for _, r := range w.routes {
		s.Mount(r.pattern, r.handler(s))
	}
}

// Patterns are the routes Mount serves, in order.
func (w Wired) Patterns() []string {
	patterns := make([]string, 0, len(w.routes))
	for _, r := range w.routes {
		patterns = append(patterns, r.pattern)
	}
	return patterns
}
