// Package entries holds the ways into the project's agents, read from .baori/entries.json: which http paths, which MCP
// tools and which schedules exist, and who may call them. An agent with no route here cannot be reached from outside.
package entries

import (
	"slices"
	"strings"
)

// The kinds of route.
const (
	KindHTTP     = "http"
	KindMCP      = "mcp"
	KindSchedule = "schedule"
)

// The auth kinds of a route.
const (
	AuthKey  = "api-key"
	AuthNone = "none"
)

// Auth is who may call a route.
type Auth struct {
	Kind  string `json:"kind"`
	Scope string `json:"scope,omitempty"`
}

// RateLimit is a fixed window per key per route.
type RateLimit struct {
	Count int    `json:"count"`
	Per   string `json:"per"`
}

// Schedule is when the clock starts an agent.
type Schedule struct {
	Cadence string `json:"cadence"`
	Every   int    `json:"every,omitempty"`
	Hour    *int   `json:"hour,omitempty"`
	Minute  *int   `json:"minute,omitempty"`
	Zone    string `json:"zone"`
}

// Route is one way in.
type Route struct {
	Kind      string     `json:"kind"`
	Address   string     `json:"address"`
	Agent     string     `json:"agent"`
	Module    string     `json:"module,omitempty"`
	File      string     `json:"file"`
	Group     string     `json:"group,omitempty"`
	Auth      Auth       `json:"auth"`
	Public    bool       `json:"public"`
	RateLimit *RateLimit `json:"rateLimit,omitempty"`
	Schedule  *Schedule  `json:"schedule,omitempty"`
}

// Table is every route the guard serves. The empty table routes nothing.
type Table struct {
	Routes []Route `json:"routes"`
}

// PathKey is an http path as routes match it: no trailing slash, except the root.
func PathKey(path string) string {
	if len(path) > 1 {
		return strings.TrimRight(path, "/")
	}
	return path
}

// HTTP gives the http route at a path.
func (t *Table) HTTP(path string) (Route, bool) {
	key := PathKey(path)
	for _, route := range t.Routes {
		if route.Kind == KindHTTP && PathKey(route.Address) == key {
			return route, true
		}
	}
	return Route{}, false
}

// OfKind gives every route of one kind, in order.
func (t *Table) OfKind(kind string) []Route {
	var found []Route
	for _, route := range t.Routes {
		if route.Kind == kind {
			found = append(found, route)
		}
	}
	return found
}

// Callable gives an agent's http and mcp routes in order: the ways a caller may start it on demand.
func (t *Table) Callable(agent string) []Route {
	var found []Route
	for _, route := range t.Routes {
		if route.Agent == agent && route.Kind != KindSchedule {
			found = append(found, route)
		}
	}
	return found
}

// MCP gives the mcp route of an agent.
func (t *Table) MCP(agent string) (Route, bool) {
	index := slices.IndexFunc(t.Routes, func(r Route) bool { return r.Kind == KindMCP && r.Agent == agent })
	if index < 0 {
		return Route{}, false
	}
	return t.Routes[index], true
}

// Open says whether any route accepts a call with no key.
func (t *Table) Open() bool {
	return slices.ContainsFunc(t.Routes, func(r Route) bool { return r.Public })
}
