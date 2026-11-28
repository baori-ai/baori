// Package entries holds the ways into the project's agents, read from .baori/entries.json: which http paths, which MCP
// tools and which schedules exist, and who may call them. An agent with no route here cannot be reached from outside.
package entries

import (
	"slices"
	"strings"
	"time"
)

// The kinds of route.
const (
	KindHTTP     = "http"
	KindMCP      = "mcp"
	KindSchedule = "schedule"
	KindSync     = "sync"
	KindWebhook  = "webhook"
)

// The auth kinds of a route.
const (
	AuthKey    = "api-key"
	AuthNone   = "none"
	AuthSign   = "signature"
	AuthUser   = "user"
	AuthClient = "client"
)

// Auth is who may call a route.
type Auth struct {
	Kind       string `json:"kind"`
	Scope      string `json:"scope,omitempty"`
	Connection string `json:"connection,omitempty"`
}

// RateLimit is a token bucket per caller per route: Burst tokens, Count when it states none, refilled Count per span.
type RateLimit struct {
	Count int    `json:"count"`
	Per   string `json:"per"`
	Burst int    `json:"burst,omitempty"`
}

// DeliveryID is where a webhook delivery carries its id: a header or a top-level field of the JSON body. With, when
// named, is a second field whose value joins the id after a colon, for a sender that reuses one id for each status.
// A header named beside a field joins the id after a colon before With, for a sender whose own id names a second.
type DeliveryID struct {
	Header string `json:"header,omitempty"`
	Field  string `json:"field,omitempty"`
	With   string `json:"with,omitempty"`
}

// Items is where a sender nests its events in one JSON object: the keys walked from the body, an array at any step
// walked item by item, the lists of the object reached whose items are the events, and the fields of that object
// each event carries with it.
type Items struct {
	Path  []string `json:"path"`
	Lists []string `json:"lists"`
	Keep  []string `json:"keep,omitempty"`
}

// Account is the vendor account a signed delivery must come from: the field of each event that names it, and the id.
type Account struct {
	Field string `json:"field"`
	ID    string `json:"id"`
}

// Signing is how a webhook delivery is verified, copied from its connection. Secret is the env key, never a value.
type Signing struct {
	Scheme          string     `json:"scheme"`
	Connection      string     `json:"connection"`
	Secret          string     `json:"secret,omitempty"`
	Tolerance       int        `json:"tolerance"`
	DeliveryID      DeliveryID `json:"deliveryId"`
	Account         *Account   `json:"account,omitempty"`
	SignatureHeader string     `json:"signatureHeader,omitempty"`
	TimestampHeader string     `json:"timestampHeader,omitempty"`
	Encoding        string     `json:"encoding,omitempty"`
	Algorithm       string     `json:"algorithm,omitempty"`
	Prefix          string     `json:"prefix,omitempty"`
	SecretEncoding  string     `json:"secretEncoding,omitempty"`
	PublicKey       string     `json:"publicKey,omitempty"`
	Timestamp       *bool      `json:"timestamp,omitempty"`
	Listed          *Listed    `json:"listed,omitempty"`
	Fetch           string     `json:"fetch,omitempty"`
	State           []string   `json:"state,omitempty"`
	Items           *Items     `json:"items,omitempty"`
	VerifyToken     string     `json:"verifyToken,omitempty"`
}

// Listed is the values a signed delivery's event must name in its field, one dot for a nested field, or it is
// answered and starts nothing.
type Listed struct {
	Field  string   `json:"field"`
	Values []string `json:"values"`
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
	Kind         string     `json:"kind"`
	Source       string     `json:"source,omitempty"`
	Set          string     `json:"set,omitempty"`
	Address      string     `json:"address"`
	Agent        string     `json:"agent"`
	Module       string     `json:"module,omitempty"`
	File         string     `json:"file"`
	Group        string     `json:"group,omitempty"`
	Auth         Auth       `json:"auth"`
	Public       bool       `json:"public"`
	RateLimit    *RateLimit `json:"rateLimit,omitempty"`
	Schedule     *Schedule  `json:"schedule,omitempty"`
	Signing      *Signing   `json:"signing,omitempty"`
	Events       *Events    `json:"events,omitempty"`
	RepeatWindow int        `json:"repeatWindow,omitempty"`
}

// Table is every route the guard serves. The empty table routes nothing.
type Table struct {
	Routes []Route `json:"routes"`
	// Deliveries is every declared delivery address by name, nil when the project declares none.
	Deliveries map[string]Delivery `json:"deliveries,omitempty"`
}

// Delivery is one declared delivery address: the https url a run's outcome is posted to and the env key of the
// secret it is signed with, never the secret's value. During a rotation it also names the env key of the secret
// being retired and when that secret stops signing.
type Delivery struct {
	URL            string    `json:"url"`
	Secret         string    `json:"secret"`
	PreviousSecret string    `json:"previousSecret,omitempty"`
	PreviousUntil  time.Time `json:"previousUntil,omitzero"`
}

// RotationLimit is the longest a previous delivery secret keeps signing; a window reaching further is never honoured.
const RotationLimit = 30 * 24 * time.Hour

// Rotating says whether an attempt sent now signs with the previous secret too: one is named and its window is still
// open, previousUntil after now and no more than RotationLimit ahead. At previousUntil itself it no longer signs.
func (d Delivery) Rotating(now time.Time) bool {
	return d.PreviousSecret != "" && now.Before(d.PreviousUntil) && !d.PreviousUntil.After(now.Add(RotationLimit))
}

// Delivery gives the declared delivery address of a name, by exact name; false when the name is not declared.
func (t *Table) Delivery(name string) (Delivery, bool) {
	found, ok := t.Deliveries[name]
	return found, ok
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

// Webhook gives the webhook route at a path.
func (t *Table) Webhook(path string) (Route, bool) {
	key := PathKey(path)
	for _, route := range t.Routes {
		if route.Kind == KindWebhook && PathKey(route.Address) == key {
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
		if route.Agent == agent && (route.Kind == KindHTTP || route.Kind == KindMCP) {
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
