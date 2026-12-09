package egret

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrBackoff marks a sync Egret did not accept: a server error or a reply naming a Retry-After. The connector backs off
// and keeps its idempotency key for the retry; it is not the opaque ErrRefused of a verify or apply refusal.
var ErrBackoff = errors.New("egret did not accept this sync")

// The intervals the sync loop keeps: a default when Egret names none, the fast interval while someone waits, the fast
// window's length, the smallest and largest backoff, and the spread fraction a random jitter adds at most.
const (
	defaultInterval = time.Minute
	fastInterval    = 5 * time.Second
	fastWindow      = 5 * time.Minute
	minBackoff      = 5 * time.Second
	maxBackoff      = 30 * time.Minute
	spread          = 0.1
)

// Connector is the server-path connector: it runs the sync loop over the in-process timers (wakes.Inside and the
// scheduler) and reads time through the engine clock seam. It holds the client, the store and the random source the
// spread and backoff draw on.
type Connector struct {
	client     *Client
	store      Store
	clock      seams.Clock
	wakes      wakes.Scheduler
	random     func() float64
	fastUntil  time.Time
	backoff    time.Duration
	lastSeen   time.Time
	updateKey  string
	syncReport SyncReport
	held       Held
	reconcile  bool
	outcome    Outcome
	ledger     Ledger
	licences   LicenceSink
	audit      AuditSink
}

// LicenceSink takes the licences a sync reply relays. Egret only carries them: the sink verifies each one itself and
// never fails the sync. licencefeed.Feed is one.
type LicenceSink interface {
	Take(licences []string)
}

// SetLicences sets where the licences of a delivered sync reply go. With none set they are left alone.
func (c *Connector) SetLicences(sink LicenceSink) {
	c.licences = sink
}

// AuditSink takes the audit batch a sync reply carries and gives what the next report answers: the signed
// confirmation or refusal, the sleep notice and the egret_settings version applied. It never fails the sync.
// auditfeed.Feed is one.
type AuditSink interface {
	Take(ctx context.Context, batch json.RawMessage, sign AuditSigner)
	Confirmation() *AuditConfirmation
	AsleepAt() int64
	SettingsSchemaVersion() int
}

// AuditSigner signs an audit confirmation's bytes with the connector's server key, the key every sync call is
// signed with, and gives the raw signature.
type AuditSigner func(payload []byte) ([]byte, error)

// SetAudit sets where the audit batch of a delivered sync reply goes and what the report answers. With none set the
// batch is left alone and the report carries no audit answer.
func (c *Connector) SetAudit(sink AuditSink) {
	c.audit = sink
}

// signAudit signs through the signing.request job with the server key the client holds.
func (c *Connector) signAudit(payload []byte) ([]byte, error) {
	held, ok := c.client.signer.(serverSigner)
	if !ok {
		return nil, errors.New("the connector holds no server key to sign the audit confirmation with")
	}
	signed, err := signRequest(held.key, payload)
	return signed.Value, err
}

// withAsks puts the audit answer onto observed state and mirrors every asks block into the sync report.
func (c *Connector) withAsks(report ObservedState) (ObservedState, ReportAsks) {
	if c.audit != nil {
		report.AuditConfirmation = c.audit.Confirmation()
		report.AsleepAt = c.audit.AsleepAt()
		report.SettingsSchemaVersion = c.audit.SettingsSchemaVersion()
	}
	return report, report.ReportAsks
}

// Outcome is the observable result of one sync, so a dropped sync caught up reads apart from a failed call backed off.
type Outcome int

// The outcomes a sync can reach: it was delivered, it was backed off after a failed call, or a drop was caught up.
const (
	OutcomeDelivered Outcome = iota
	OutcomeBackoff
	OutcomeCaughtUp
)

// NewConnector returns a connector over a client, a store, the engine clock seam, the in-process wake scheduler and a
// random source. The wake scheduler is wakes.Inside on the server path, which arms nothing.
func NewConnector(client *Client, store Store, clock seams.Clock, timers wakes.Scheduler,
	random func() float64,
) *Connector {
	return &Connector{client: client, store: store, clock: clock, wakes: timers, random: random}
}

// SetReport carries the last applied desired-state and permission-snapshot sequence numbers and hashes every sync body
// reports, so a restored Egret notices a document it never issued.
func (c *Connector) SetReport(report SyncReport) {
	c.syncReport = report
}

// SetHeld carries the signed documents the connector holds, supplied on the next outbound sync when a reconcile asks.
func (c *Connector) SetHeld(held Held) {
	c.held = held
}

// refresh reads back the marks and held documents the apply pipeline saved, so the next sync reports them.
func (c *Connector) refresh() {
	if c.store == nil {
		return
	}
	state, err := c.store.Load()
	if err != nil {
		return
	}
	c.SetReport(state.Held.Report())
	c.SetHeld(state.Held)
}

// Outcome reports the result of the last sync, so a drop caught up reads apart from a failed call backed off.
func (c *Connector) Outcome() Outcome {
	return c.outcome
}

// BeginFast opens the fast window: for up to five minutes the connector syncs every few seconds while someone waits.
func (c *Connector) BeginFast(now time.Time) {
	c.fastUntil = now.Add(fastWindow)
}

// Next is the wait before the next sync after a reply: the fast interval while the fast window is open, otherwise the
// interval the reply names or the default, each plus a random jitter, so the wait never falls below the interval and
// many connectors restarting at once spread out. A reply resets the backoff.
func (c *Connector) Next(reply Reply, now time.Time) time.Duration {
	c.backoff = 0
	if now.Before(c.fastUntil) {
		return c.spread(fastInterval)
	}
	base := defaultInterval
	if reply.IntervalSeconds > 0 {
		base = time.Duration(reply.IntervalSeconds) * time.Second
	}
	return c.spread(base)
}

// Backoff is the wait after a failed sync: the backoff doubles each time within the ceiling, plus a random jitter. The
// jitter is taken before the max with any Retry-After the reply named, so the named Retry-After is a hard floor the
// next call is never sent before.
func (c *Connector) Backoff(reply Reply, now time.Time) time.Duration {
	_ = now
	if c.backoff == 0 {
		c.backoff = minBackoff
	} else {
		c.backoff = min(2*c.backoff, maxBackoff)
	}
	wait := c.spread(c.backoff)
	if after := time.Duration(reply.RetryAfter) * time.Second; after > wait {
		wait = after
	}
	return wait
}

func (c *Connector) spread(base time.Duration) time.Duration {
	return base + time.Duration(float64(base)*spread*c.draw())
}

func (c *Connector) draw() float64 {
	if c.random == nil {
		return 0.5
	}
	return c.random()
}

// FirstWait is the random wait before the first sync after a start, up to the smallest backoff, so connectors that
// restart together do not all call Egret in the same instant.
func (c *Connector) FirstWait() time.Duration {
	return time.Duration(float64(minBackoff) * c.draw())
}

// LastSeen is when Egret last accepted a sync, the zero time before the first.
func (c *Connector) LastSeen() time.Time {
	return c.lastSeen
}

// Health reports the connector's health from its last successful sync and the clock.
func (c *Connector) Health() Health {
	return healthAt(c.lastSeen, c.clock.Now())
}

// SyncBody is the signed payload of one outbound sync: the observed state with its own freshness, the last applied
// sequence numbers and hashes every sync reports, the signed documents the connector supplies when a reconcile asks,
// the freshness inside the signed bytes and the contract version. It carries no inbound channel: the connector is
// outbound only. It travels as a DSSE envelope with payload type application/vnd.baori.c9.sync-call.v1+json signed with
// the server key, and is the sync-call.json shape.
type SyncBody struct {
	Observed ObservedState `json:"observed"`
	Report   SyncReport    `json:"report"`
	Supplied *Supplied     `json:"supplied,omitempty"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// Supplied is the signed documents the connector hands back on an outbound sync when a reconcile case asks for them,
// each the DSSE envelope as received.
type Supplied struct {
	Desired  json.RawMessage `json:"desired"`
	Snapshot json.RawMessage `json:"snapshot"`
}

// syncLifetime is how long an outbound sync call and its observed state live.
const syncLifetime = 5 * time.Minute

// Sync sends one observed-state report and reads the reply, recording the time it was last seen. It keys one logical
// update with a stable idempotency key reused on a retry and distinct on a new sync, carries the last applied numbers
// and hashes and any supplied documents, and gives the reply and the wait before the next sync, from the reply on
// success and the backoff on failure.
func (c *Connector) Sync(ctx context.Context, report ObservedState) (Reply, time.Duration, error) {
	body, err := c.encodeBody(report)
	if err != nil {
		c.outcome = OutcomeBackoff
		return Reply{}, c.Backoff(Reply{}, c.clock.Now()), err
	}
	if c.updateKey == "" {
		c.updateKey = c.client.Nonce()
	}
	call := Call{IdempotencyKey: c.updateKey, ContractVersion: ContractVersion, Body: body}
	reply, err := c.client.Post(ctx, call, "/connector/sync")
	now := c.clock.Now()
	if err != nil {
		c.outcome = OutcomeBackoff
		return reply, c.Backoff(reply, now), err
	}
	if !delivered(reply) {
		c.outcome = OutcomeBackoff
		return reply, c.Backoff(reply, now), ErrBackoff
	}
	c.settle(reply, now)
	if c.licences != nil && len(reply.Licences) > 0 {
		c.licences.Take(reply.Licences)
	}
	if c.audit != nil && len(reply.Audit) > 0 {
		c.audit.Take(ctx, reply.Audit, c.signAudit)
	}
	return reply, c.Next(reply, now), nil
}

// delivered says whether a sync reply was accepted. A server error or a reply naming a Retry-After is a not-delivered
// attempt: the connector backs off, keeps its idempotency key for the retry, and does not count the sync as seen.
func delivered(reply Reply) bool {
	return reply.status < 500 && reply.RetryAfter == 0
}

func (c *Connector) settle(reply Reply, now time.Time) {
	c.updateKey = ""
	c.lastSeen = now
	c.reconcile = reply.Reconcile
	c.outcome = OutcomeDelivered
	if reply.Dropped {
		c.reconcile = true
		c.outcome = OutcomeCaughtUp
	}
	if reply.Fast {
		c.BeginFast(now)
	}
}

// encodeBody signs the observed state and the sync call, each with a fresh nonce and the next outbound sequence of its
// document type, persisted before the call leaves so a restart never reuses one, and gives the sync-call envelope.
func (c *Connector) encodeBody(report ObservedState) ([]byte, error) {
	report, asks := c.withAsks(report)
	if err := report.Valid(); err != nil {
		return nil, err
	}
	now := c.clock.Now()
	report.ContractVersion = ContractVersion
	report.Freshness = NewFreshness(now, syncLifetime, c.nextSequence(dsse.PayloadTypeC9ObservedState))
	payload := SyncBody{Observed: report, Report: c.syncReport, ContractVersion: ContractVersion}
	payload.Report.ReportAsks = asks
	if desired, snapshot := c.held.Supply(); c.reconcile && (desired != "" || snapshot != "") {
		payload.Supplied = &Supplied{Desired: envelopeOrNull(desired), Snapshot: envelopeOrNull(snapshot)}
	}
	payload.Freshness = NewFreshness(now, syncLifetime, c.nextSequence(dsse.PayloadTypeC9SyncCall))
	body, err := SignDocument(c.client.signer, dsse.PayloadTypeC9SyncCall, payload)
	if err != nil {
		return nil, err
	}
	if len(body) > MaxBody {
		return nil, ErrRefused
	}
	return body, nil
}

// nextSequence raises and persists the outbound sequence of a document type for this enrolment and server key. With
// no store, or one that cannot load or save, the connector keeps the sequence in memory for this run.
func (c *Connector) nextSequence(pt dsse.PayloadType) int64 {
	if seq, ok := c.persistedSequence(pt); ok {
		return seq
	}
	var seq int64
	c.ledger, seq = c.ledger.Next("", c.client.signer.KeyID(), pt)
	return seq
}

func (c *Connector) persistedSequence(pt dsse.PayloadType) (int64, bool) {
	if c.store == nil {
		return 0, false
	}
	state, err := c.store.Load()
	if err != nil {
		return 0, false
	}
	ledger, seq := state.Ledger.Next(state.Enrolment, c.client.signer.KeyID(), pt)
	state.Ledger = ledger
	return seq, c.store.Save(state) == nil
}

func envelopeOrNull(text string) json.RawMessage {
	if text == "" || !json.Valid([]byte(text)) {
		return json.RawMessage("null")
	}
	return json.RawMessage(text)
}

// The health codes the connector reports. They are codes, never text.
const (
	HealthOK      = "ok"
	HealthStale   = "stale"
	HealthUnknown = "unknown"
)

// staleAfter is how long after the last successful sync the connector counts as stale.
const staleAfter = 15 * time.Minute

// Health is the connector's own health: a code and when it was last seen by Egret.
type Health struct {
	Code     string    `json:"code"`
	LastSeen time.Time `json:"last_seen"`
}

// healthAt builds the health from the last seen time and now: unknown with no last seen, stale past the window, ok
// otherwise.
func healthAt(lastSeen, now time.Time) Health {
	switch {
	case lastSeen.IsZero():
		return Health{Code: HealthUnknown}
	case now.Sub(lastSeen) > staleAfter:
		return Health{Code: HealthStale, LastSeen: lastSeen}
	default:
		return Health{Code: HealthOK, LastSeen: lastSeen}
	}
}
