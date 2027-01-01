// Package location is the location gate (FR-8, OQ-6): the two routes a signed location request creates a
// location and attaches its environments through, in the customer's own cloud account, by drivers.Driver
// CreateLocation and AttachEnvironment.
//
// Who may call (AF-D112, AF-D133, AF-D159): there is no token or password. The request is a Sigstore bundle signed by
// a key of the current trust policy; the trust policy of each environment the call covers must allow the signer, and
// production needs a present person (a strict presence key). An unsigned body, another location or environment than
// the path, an expired request and a request already used are refused. Every call is audited with who, when and
// which environment. An answer names resources only: never a memory key, a secret value, a driver error or an ARN.
//
// Wiring (WIE): build one Options and mount
//
//	mux.Handle(chain.LocationPattern, location.NewCreateHandler(o))
//	mux.Handle(chain.LocationEnvironmentPattern, location.NewAttachHandler(o))
//	mux.Handle(chain.LocationDeployPattern, location.NewDeployHandler(location.DeployOptions{Options: o, ...}))
//	mux.Handle(chain.LocationOperationsPattern, location.NewOperationsHandler(operations))
//
// with operations a location.OperationsOptions over o, o.Signers = policyapi.Signers(policies), o.Driver the deploy
// target's driver, o.Nonces = &location.NonceFiles{Dir: <connector folder>}, o.Audit a location.AuditLog on the audit
// file, o.Company the company the deploy target names, o.Now the server clock and, when the driver has one, o.Names
// its namer. Each handler is already behind the route's per-caller limiter and 64 KiB body limit; road.WithOnRefuse
// and chain.NamingPolicy may wrap it.
package location

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The tags the gate hands the driver: the location on CreateLocation, and on AttachEnvironment whether the
// environment is production and, when the request sets it, how many days its log groups keep events. They hold no
// secret, key or policy material.
const (
	TagLocation         = "baori.location"
	TagProduction       = "baori.production"
	TagLogRetentionDays = "baori.log-retention-days"
)

// locationName is the shape of a path location (location-upload.json Location).
var locationName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Options is what the location routes need: the policy signers, the driver, the replay guard, the audit log, the
// company the environments belong to, the driver's namer (optional), the clock and the per-caller limiter (nil is
// the route default). DriverFor, when set, builds the driver for each call and Driver is never used: for AWS the
// connector binds it to a driver over credentials assumed from the customer's role for that call (assume.Role), and
// a role not set or not assumable refuses the call; nothing falls back to the connector's own credentials. Attached
// keeps the environments the attach route attached, which the deploy route deploys to.
type Options struct {
	Signers   seams.PolicySigners
	Driver    drivers.Driver
	DriverFor func(ctx context.Context, place Place) (drivers.Driver, error)
	Attached  Attached
	Nonces    Nonces
	Audit     *AuditLog
	Company   string
	Names     Namer
	Now       seams.Now
	Limiter   *chain.Limiter
}

type handler struct {
	o      Options
	route  chain.Route
	attach bool
}

// NewCreateHandler is PUT /_baori/v1/locations/{location}: it creates the location the signed request names, once
// every environment the request names allows the signer. Mount it on chain.LocationPattern.
func NewCreateHandler(o Options) http.Handler {
	return mounted(handler{o: defaults(o), route: chain.LocationRoute()})
}

// NewAttachHandler is PUT /_baori/v1/locations/{location}/environments/{environment}: it attaches the one environment
// of the signed request the path names. Mount it on chain.LocationEnvironmentPattern.
func NewAttachHandler(o Options) http.Handler {
	return mounted(handler{o: defaults(o), route: chain.LocationEnvironmentRoute(), attach: true})
}

func defaults(o Options) Options {
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// mounted puts a handler behind its route's per-caller limiter and body limit.
func mounted(h handler) http.Handler {
	limiter := h.o.Limiter
	if limiter == nil {
		limiter = chain.NewLimiter(clock{now: h.o.Now})
	}
	return chain.Limit(h.route, limiter, chain.BodyLimit(h.route, h))
}

// call is one call as the audit sees it.
type call struct {
	location     string
	environment  string
	environments []string
	signed       signed
	// production is the mark an attach keeps of the environment, nil when nobody knows.
	production *bool
}

// ServeHTTP checks, in this order: the path, the media type (wrong-media-type), the signed bundle (bad-bundle,
// signer-not-trusted), the request's location and environment against the path (location-other-location,
// location-other-environment), its life (location-request-expired), the trust policy of each environment the call
// covers (signer-not-trusted, location-needs-person) and the replay guard (location-request-replayed). Then it runs
// the driver: a failure is location-driver-failed and frees the request to finish the call later.
func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, code := h.check(r)
	if code == "" {
		code = h.take(c)
	}
	if code != "" {
		h.refused(w, c, code)
		return
	}
	names, code := h.run(r.Context(), c)
	if code != "" {
		_ = h.o.Nonces.Release(replayKey(c.signed.doc, c.environment))
		h.refused(w, c, code)
		return
	}
	event := EventLocationCreated
	if h.attach {
		event = EventEnvironmentAttached
	}
	h.audit(c, event, "")
	write(w, http.StatusCreated, answerOf(c.location, c.environment, names))
}

// check reads the call and checks everything before the replay guard, or gives the refusal code.
func (h handler) check(r *http.Request) (call, string) {
	var c call
	if c.location = r.PathValue(chain.LocationParam); !locationName.MatchString(c.location) {
		return call{}, chain.CodeLocationOtherLocation
	}
	if h.attach {
		environment, ok := h.route.Environment(r)
		if !ok {
			return call{location: c.location}, chain.CodeLocationOtherEnvironment
		}
		c.environment = environment
	}
	if !mediaIs(r.Header.Get("Content-Type")) {
		return c, chain.CodeWrongMediaType
	}
	var code string
	if c.signed, code = read(r, h.o.Signers); code != "" {
		return c, code
	}
	return c, h.matches(&c)
}

// matches checks the verified request against the path, its life and the trust policy, and names the environments
// the call covers.
func (h handler) matches(c *call) string {
	doc := c.signed.doc
	covered := doc.Environments
	if doc.Location != c.location {
		return chain.CodeLocationOtherLocation
	}
	if h.attach {
		environment, ok := named(doc, c.environment)
		if !ok {
			return chain.CodeLocationOtherEnvironment
		}
		covered = []contract.LocationRequestLocationEnvironmentDef{environment}
	}
	for _, environment := range covered {
		c.environments = append(c.environments, environment.Name)
	}
	if !inWindow(doc, h.o.Now()) {
		return chain.CodeLocationRequestExpired
	}
	if code := allowed(c.signed.by, covered); code != "" || !h.attach || h.o.Attached == nil {
		return code
	}
	return h.marked(c, covered[0])
}

// marked works out what the gate keeps of whether the environment is production. A request raises that mark; only one
// signed by a present person lowers it, and an attach that would lower it is refused before the cloud is asked
// anything. A mark nobody made stays unknown until such a person makes it.
func (h handler) marked(c *call, asked contract.LocationRequestLocationEnvironmentDef) string {
	was, held, err := h.o.Attached.Of(c.location, asked.Name)
	if err != nil {
		return chain.CodeStateNotWritable
	}
	production := isProduction(asked)
	c.production = &production
	if !held || production || signedWith(c.signed.by, true) {
		return ""
	}
	if c.production = was.Production; was.Production != nil && *was.Production {
		return chain.CodeLocationNeedsPerson
	}
	return ""
}

// take marks the request used for this call: location-request-replayed when it was used already.
func (h handler) take(c call) string {
	if h.o.Nonces == nil {
		return chain.CodeStateNotWritable
	}
	taken, err := h.o.Nonces.Take(replayKey(c.signed.doc, c.environment), expiry(c.signed.doc), h.o.Now())
	switch {
	case err != nil:
		return chain.CodeStateNotWritable
	case !taken:
		return chain.CodeLocationRequestReplayed
	}
	return ""
}

// run builds the driver for the call, creates the location and, for an attach, attaches the environment and keeps the
// attachment; it gives the names the driver's namer gives, or the refusal code. The driver's error is never read: it
// may carry what the answer must not.
func (h handler) run(ctx context.Context, c call) ([]Resource, string) {
	doc := c.signed.doc
	driver, err := h.o.driverFor(ctx, Place{Location: doc.Location, Account: doc.Account, Region: doc.Region})
	if err != nil {
		return nil, driverCode(err)
	}
	place := drivers.Location{
		Account: doc.Account, Region: doc.Region, Tags: map[string]string{TagLocation: doc.Location},
	}
	if h.attach {
		return h.attachTo(ctx, driver, place, c)
	}
	_, err = driver.CreateLocation(ctx, place)
	return nil, codeOf(err)
}

// attachTo attaches the call's environment, once the driver says it is this location's own, and keeps the attachment.
func (h handler) attachTo(ctx context.Context, driver drivers.Driver, place drivers.Location, c call) (
	[]Resource, string,
) {
	doc := c.signed.doc
	asked, _ := named(doc, c.environment)
	environment, err := h.environmentOf(doc, asked)
	if err != nil {
		return nil, chain.CodeStateNotWritable
	}
	if code := ownerCode(ctx, driver, place, environment); code != "" {
		return nil, code
	}
	ref, err := driver.CreateLocation(ctx, place)
	if err != nil {
		return nil, chain.CodeLocationDriverFailed
	}
	attached, err := driver.AttachEnvironment(ctx, ref, environment)
	if err != nil {
		return nil, attachCode(err)
	}
	if h.o.Attached != nil && h.o.Attached.Mark(doc.Location, environment.Name,
		Attachment{
			Account: doc.Account, Region: doc.Region, LocationID: attached.Location.ID, EnvironmentID: attached.ID,
			Production: c.production,
		}) != nil {
		return nil, chain.CodeStateNotWritable
	}
	if h.o.Names == nil {
		return nil, ""
	}
	return h.o.Names(ref, attached), ""
}

// Place is where one gate call works: the location, and the account and region the customer's role is assumed in.
type Place struct {
	Location string
	Account  string
	Region   string
}

// driverFor is the driver of one call: the one DriverFor builds when it is set, else the bound Driver.
func (o Options) driverFor(ctx context.Context, place Place) (drivers.Driver, error) {
	if o.DriverFor != nil {
		return o.DriverFor(ctx, place)
	}
	if o.Driver == nil {
		return nil, errNoDriver
	}
	return o.Driver, nil
}

// driverCode is the refusal of a driver that could not be built: location-role-missing when the customer's role is
// not set, location-role-refused when STS would not assume it, and location-driver-failed otherwise.
func driverCode(err error) string {
	switch {
	case errors.Is(err, assume.ErrMissing):
		return chain.CodeLocationRoleMissing
	case errors.Is(err, assume.ErrRefused):
		return chain.CodeLocationRoleRefused
	}
	return chain.CodeLocationDriverFailed
}

// codeOf is location-driver-failed for a driver error and nothing for none.
func codeOf(err error) string {
	if err != nil {
		return chain.CodeLocationDriverFailed
	}
	return ""
}

// environmentTags tells the driver whether the environment is production and its log retention when set.
func environmentTags(environment contract.LocationRequestLocationEnvironmentDef) map[string]string {
	tags := map[string]string{TagProduction: strconv.FormatBool(isProduction(environment))}
	if environment.LogRetentionDays != nil {
		tags[TagLogRetentionDays] = strconv.FormatInt(*environment.LogRetentionDays, 10)
	}
	return tags
}

// refused audits a refusal and answers it.
func (h handler) refused(w http.ResponseWriter, c call, code string) {
	event := EventLocationRefused
	if code == chain.CodeLocationDriverFailed || code == chain.CodeLocationRoleRefused {
		event = EventLocationFailed
	}
	h.audit(c, event, code)
	refuse(w, h.route, code)
}

// audit appends the record of a call. A nil log records nothing; a log that cannot be written never undoes a call.
func (h handler) audit(c call, event, code string) {
	if h.o.Audit == nil {
		return
	}
	environments := c.environments
	if environments == nil && c.environment != "" {
		environments = []string{c.environment}
	}
	record := AuditRecord{
		At: h.o.Now(), Event: event, Code: code, Location: c.location, Environments: environments,
		Digest: c.signed.digest,
	}
	_ = h.o.Audit.Record(who(record, c.signed.by))
}

// errNoDriver stops a call when the connector bound no driver; it is answered as location-driver-failed.
var errNoDriver = errors.New("location: no driver is bound")

// clock is a seams.Now as the engine clock the limiter reads; it never sleeps.
type clock struct {
	now seams.Now
}

func (c clock) Now() time.Time { return c.now() }

func (clock) Sleep(context.Context, time.Duration) error { return nil }
