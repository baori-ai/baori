package location

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
)

// The operations of the gate's closed list (gate-request.json).
const (
	OpSleepSet      = "sleep.set"
	OpDatabaseWake  = "run_database.wake"
	OpConsoleWake   = "console.wake"
	OpLifecycleSet  = "lifecycle.set"
	OpRunningRemove = "running.remove"
	OpStopRaise     = "emergency_stop.raise"
	OpPinnedRead    = "pinned_runs.read"
	OpAccessEnd     = "egret_access.end"
	OpStopRelease   = "emergency_stop.release"
	OpPinnedChoose  = "pinned_runs.choose"
	OpAccessRestore = "egret_access.restore"
)

// Operations is the gate's closed list.
func Operations() []string {
	return []string{
		OpSleepSet, OpDatabaseWake, OpConsoleWake, OpLifecycleSet, OpRunningRemove, OpStopRaise, OpPinnedRead,
		OpAccessEnd, OpStopRelease, OpPinnedChoose, OpAccessRestore,
	}
}

// OperationLimit is how long one operation may take in the gate. A caller waits longer than this.
const OperationLimit = 60 * time.Second

// operationsPerMinute is how many operations one environment takes in a minute. An emergency stop is not counted, so
// no flood of other requests holds one up.
const operationsPerMinute = 30

// The route's own limits before a signature is read: requests a minute from one caller, and requests at once. They are
// wide, as an operation may take a minute and none may keep an emergency stop out.
const (
	requestsPerMinute = 120
	requestsAtOnce    = 64
)

// OperationsOptions is what the operations route needs: the location Options, Egret's gate keys, the id of this server
// as its fingerprint names it, the connector folder the outcomes and the order of the settings are kept in, and the
// timer of an operation's limit (nil is time.After). The Limiter of the Options is not used: this route has its own.
type OperationsOptions struct {
	Options
	Egret  GateKeys
	Server func() string
	Dir    string
	After  func(time.Duration) <-chan time.Time
}

// operations is POST /_baori/v1/locations/{location}/operations.
type operations struct {
	o       OperationsOptions
	records *gateRecords
	limiter *chain.Limiter
	locks   locks
	// access is held for reading by each operation of Egret's, so the end of its access waits for them.
	access sync.RWMutex
}

// NewOperationsHandler is the operations route (gate-upload.json): one signed gate request asks for one operation of
// the closed list on an attached environment. Mount it on chain.LocationOperationsPattern.
func NewOperationsHandler(o OperationsOptions) http.Handler {
	o.Options = defaults(o.Options)
	if o.After == nil {
		o.After = time.After
	}
	h := &operations{o: o, records: &gateRecords{dir: o.Dir}, limiter: &chain.Limiter{
		PerMinute: operationsPerMinute, InFlight: operationsPerMinute, Clock: clock{now: o.Now},
	}}
	limiter := &chain.Limiter{PerMinute: requestsPerMinute, InFlight: requestsAtOnce, Clock: clock{now: o.Now}}
	route := chain.LocationOperationsRoute()
	return chain.Limit(route, limiter, chain.BodyLimit(route, h))
}

// asked is one gate request as the gate has read it so far.
type asked struct {
	location    string
	operation   string
	environment string
	digest      string
	payload     []byte
	doc         contract.GateRequest
	issued      time.Time
	expires     time.Time
	who         caller
	attachment  Attachment
	attached    bool
	sharing     []Attachment
	auditGap    bool
	// failed is what the operation ended with, when it did not go well.
	failed error
}

// ServeHTTP checks, in this order: the path, the media type, the size, the signature, that the operation is offered,
// the shape, the server and the location, the life of the request, whether the caller may ask it, the attachment and
// whether two locations hold it. Then, holding the environment's lock, it takes the nonce, answers a kept outcome of
// the same idempotency key, refuses a setting signed before the last one, builds the driver and does the operation.
// Nothing before the signature is audited; every refusal after it is one audit line.
func (h *operations) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c := &asked{location: r.PathValue(chain.LocationParam)}
	if code := h.prove(r, c); code != "" {
		refuse(w, chain.LocationOperationsRoute(), code)
		return
	}
	for _, check := range []func(*asked) string{h.understood, h.inPlace, h.permitted, h.onEnvironment} {
		if code := check(c); code != "" {
			h.refuse(w, c, code)
			return
		}
	}
	if c.operation != OpStopRaise {
		done, ok := h.limiter.Take(c.lock())
		if !ok {
			h.refuse(w, c, chain.CodeTooManyUploads)
			return
		}
		defer done()
	}
	free := h.locks.take(c.lock())
	defer free()
	h.act(context.WithoutCancel(r.Context()), w, c)
}

// understood reads the operation's name first, so an operation the gate does not offer is refused as such whatever else
// the request holds, then the whole shape.
func (*operations) understood(c *asked) string {
	var named struct {
		Operation *string `json:"operation"`
	}
	if json.Unmarshal(c.payload, &named) != nil || named.Operation == nil {
		return chain.CodeBadBundle
	}
	c.operation = *named.Operation
	if !slices.Contains(Operations(), c.operation) {
		return chain.CodeGateOperationNotOffered
	}
	if !shaped("gate-request", c.payload) || !road.Strict(c.payload, &c.doc) {
		return chain.CodeBadBundle
	}
	if c.doc.Environment != nil {
		c.environment = *c.doc.Environment
	}
	return ""
}

// inPlace checks the server, the location and the life of the request. The life has no skew: a request works from the
// second it was signed until it expires, at most 300 seconds later.
func (h *operations) inPlace(c *asked) string {
	if h.o.Server == nil || h.o.Server() == "" || c.doc.Server != h.o.Server() {
		return chain.CodeGateOtherServer
	}
	if c.doc.Location != c.location {
		return chain.CodeLocationOtherLocation
	}
	issued, expires, ok := c.doc.Window()
	now := h.o.Now()
	if !ok || now.Before(issued) || now.After(expires) {
		return chain.CodeGateRequestExpired
	}
	c.issued, c.expires = issued, expires
	return ""
}

// onEnvironment checks that the environment is attached here, and that no second location holds it when the operation
// would change it for both. Reads, sleep, the wakes and an emergency stop still run on a shared one.
func (h *operations) onEnvironment(c *asked) string {
	if c.environment == "" {
		return ""
	}
	if !c.attached {
		return h.onNone(c)
	}
	sharing, err := h.o.Attached.Sharing(c.attachment)
	if err != nil && c.operation != OpStopRaise {
		return chain.CodeStateNotWritable
	}
	if c.sharing = sharing; len(sharing) > 1 && slices.Contains([]string{OpRunningRemove, OpLifecycleSet}, c.operation) {
		return chain.CodeLocationShared
	}
	return ""
}

// onNone passes a removal that was done and is asked again with its own idempotency key, so a lost answer is given
// again, and refuses everything else on an environment that is not attached.
func (h *operations) onNone(c *asked) string {
	if c.operation == OpRunningRemove {
		if was, found, err := h.records.outcomeOf(c.key(), h.o.Now()); err == nil && found && was.Wish == c.wish() {
			return ""
		}
	}
	return chain.CodeLocationNotAttached
}

// act does one permitted request while its environment is locked.
func (h *operations) act(ctx context.Context, w http.ResponseWriter, c *asked) {
	defer h.asking(c)()
	if code := h.fresh(c); code != "" {
		h.refuse(w, c, code)
		return
	}
	key := c.key()
	kept, code := h.kept(c, key)
	switch {
	case code != "":
		h.refuse(w, c, code)
		return
	case kept != nil:
		h.answer(w, c, *kept, kept.Outcome)
		return
	case c.environment != "" && !c.attached:
		h.refuse(w, c, chain.CodeLocationNotAttached)
		return
	}
	if code := h.records.inOrder(c.lock(), c.operation, c.issued, h.o.Now()); code != "" {
		h.refuse(w, c, code)
		return
	}
	driver, err := h.driverOf(ctx, c)
	if err != nil {
		h.refuse(w, c, driverCode(err))
		return
	}
	if h.record(c, auditAsked, "") != nil && !h.goesOn(c) {
		h.refuse(w, c, chain.CodeStateNotWritable)
		return
	}
	h.effect(ctx, w, c, driver, key)
}

// driverOf is the driver of the environment an operation names, and none for one on Egret's access.
func (h *operations) driverOf(ctx context.Context, c *asked) (drivers.Driver, error) {
	if c.environment == "" {
		return nil, nil //nolint:nilnil // an operation on the access names no environment
	}
	return h.o.driverFor(ctx, Place{
		Location: c.location, Account: c.attachment.Account, Region: c.attachment.Region,
	})
}

// asking holds the end of Egret's access back while an operation of Egret's runs, and gives what lets it go.
func (h *operations) asking(c *asked) func() {
	if c.who.kind != SignerEgret || c.operation == OpAccessEnd {
		return func() {}
	}
	h.access.RLock()
	return h.access.RUnlock
}

// fresh asks once more whether Egret may still ask, now that nothing can end its access, then takes the nonce.
func (h *operations) fresh(c *asked) string {
	if code := h.ended(c); code != "" {
		return code
	}
	return h.once(c)
}

// goesOn says whether a request goes on when something about it cannot be written: an emergency stop does, and its
// answer names the gap.
func (*operations) goesOn(c *asked) bool {
	c.auditGap = c.operation == OpStopRaise
	return c.auditGap
}

// once takes the request's nonce. It is never given back, also when the cloud fails: a retry is signed afresh.
func (h *operations) once(c *asked) string {
	if h.o.Nonces == nil {
		return chain.CodeStateNotWritable
	}
	taken, err := h.o.Nonces.Take(keyOf("gate", c.doc.Nonce), c.expires, h.o.Now())
	switch {
	case err != nil && !h.goesOn(c):
		return chain.CodeStateNotWritable
	case err == nil && !taken:
		return chain.CodeGateRequestReplayed
	}
	return ""
}

// effect does the operation within its limit, keeps the outcome when all of it was done, and answers.
func (h *operations) effect(ctx context.Context, w http.ResponseWriter, c *asked, driver drivers.Driver, key string) {
	did, err := h.within(ctx, func(ctx context.Context) (did, error) {
		return h.do(ctx, driver, c)
	})
	if err != nil {
		c.failed = err
		h.refuse(w, c, operationCode(err))
		return
	}
	answer := c.answer(did)
	outcome := answer.Outcome
	if did.partly {
		outcome = auditPartly
	} else if h.records.keep(key, kept(h.o.Now(), c, answer)) != nil && !h.goesOn(c) {
		h.refuse(w, c, chain.CodeStateNotWritable)
		return
	}
	h.answer(w, c, answer, outcome)
}

// locks holds one lock for each environment, for the check and the effect together.
type locks struct {
	mu   sync.Mutex
	held map[string]*sync.Mutex
}

// take waits for a lock and gives the function that frees it.
func (l *locks) take(key string) func() {
	l.mu.Lock()
	if l.held == nil {
		l.held = map[string]*sync.Mutex{}
	}
	one, ok := l.held[key]
	if !ok {
		one = &sync.Mutex{}
		l.held[strings.Clone(key)] = one
	}
	l.mu.Unlock()
	one.Lock()
	return one.Unlock
}
