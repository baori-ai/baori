package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/aimark"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/fixit"
	"github.com/baori-ai/baori/runtime/internal/egret/golive"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
	"github.com/baori-ai/baori/runtime/internal/egret/widening"
)

// The settings of the runtime road on this server.
const (
	// originSetting is this server's own HTTPS origin, the relying party of its passkeys. Unset, no passkey page is
	// served: a production release and a widening policy then wait, since nobody can confirm them.
	originSetting = "BAORI_CONNECTOR_ORIGIN"
	// serverSetting is this server's name as a viewing link's audience.server names it; unset, the origin's host.
	serverSetting = "BAORI_SERVER_NAME"
	// egretOriginSetting is the Egret origin the viewing link page takes a link from.
	egretOriginSetting = "BAORI_EGRET_ORIGIN"
	// feedSetting is the policy feed file the connector writes and the guard reads, on a volume both share.
	feedSetting = "BAORI_POLICY_FEED"
	// countsSetting is the counts file the guard writes and observed state reads.
	countsSetting = "BAORI_GUARD_COUNTS"
	// settleEvery is how often a team-of-two removal past its 72 hours is made final.
	settleEvery = time.Minute
	// viewLinksFile is the file under the connector folder the spent viewing links live in.
	viewLinksFile = "view-links.json"
)

// roadParts are the runtime road's parts on this server's state volume: the people documents, the road's sequences
// and progress, the failed-try counter, the Go live confirmations, the widenings held, the AI mark, the server
// passkey (nil with no origin set), the spent viewing links, what the trimmed C9 refused, and the policy feed.
type roadParts struct {
	people    *feedingPeople
	sequences *road.Sequences
	progress  *road.Progress
	tries     *fixit.Counter
	confirmed *golive.Store
	widenings *widening.Store
	marks     *aimark.Source
	passkeys  *passkey.Verifier
	spent     *viewlink.SpentLinks
	views     *viewlink.Counts
	c9        *apply.C9Refused
	feed      *feedWriter
	waiting   *waitingUploads
	origin    string
}

// roadOf opens every road store under the connector's folder. A folder that cannot be written stops the connector.
func (w wiring) roadOf(env func(string) string, dir string, parts chainParts) (*roadParts, error) {
	tries, err := fixit.Open(dir)
	if err != nil {
		return nil, err
	}
	confirmed, err := golive.Open(dir)
	if err != nil {
		return nil, err
	}
	widenings, err := widening.Open(dir)
	if err != nil {
		return nil, err
	}
	spent, err := viewlink.OpenSpent(filepath.Join(dir, viewLinksFile), w.clock.Now)
	if err != nil {
		return nil, err
	}
	feed := &feedWriter{
		path: env(feedSetting), policies: parts.policies, people: road.PeopleFiles{Dir: dir}, now: w.clock.Now,
	}
	r := &roadParts{
		people:    &feedingPeople{PeopleFiles: road.PeopleFiles{Dir: dir}, feed: feed},
		sequences: &road.Sequences{Dir: dir}, progress: &road.Progress{}, tries: tries, confirmed: confirmed,
		widenings: widenings, spent: spent, views: &viewlink.Counts{}, c9: &apply.C9Refused{}, feed: feed,
		marks:   aimark.New(aimark.Options{Ledger: parts.ledger, Sources: parts.builder}),
		waiting: &waitingUploads{held: map[string]seams.DesiredUpload{}}, origin: env(originSetting),
	}
	if r.origin == "" {
		_, _ = fmt.Fprintf(w.log, "connector: %s is unset, so no passkey page is served and production releases and "+
			"widening policies wait\n", originSetting)
		return r, nil
	}
	r.passkeys, err = passkey.New(passkey.Options{
		Dir: dir, Origin: r.origin, Persons: personsOf(parts), Now: w.clock.Now,
		Log: slog.New(slog.NewJSONHandler(w.log, nil)),
	})
	if err != nil {
		return nil, fmt.Errorf("set %s to this server's own https origin, such as https://server.example.com: %w",
			originSetting, err)
	}
	return r, nil
}

// personsOf gives the distinct keys[].person ids of the policy in force: the people who may hold a server passkey.
func personsOf(parts chainParts) passkey.Persons {
	return func(context.Context) ([]string, error) {
		current, found, err := parts.current()
		if err != nil || !found {
			return nil, err
		}
		var persons []string
		for _, key := range current.Policy.Keys {
			if !slices.Contains(persons, key.Person) {
				persons = append(persons, key.Person)
			}
		}
		return persons, nil
	}
}

// mountRoad mounts the runtime road on the public mux: desired state, trusted roots, people documents, rollback, the
// approved releases, the fix-it count, the shell's assets, and, with a server passkey, the enrol, Go live, widening
// and viewing link pages. Every road reply names the policy in force.
func (w wiring) mountRoad(mux *http.ServeMux, p chainParts, r *roadParts, pipe *apply.Pipeline, s egret.Settings,
	pinned egret.Pinned,
) {
	signers := policyapi.Signers(p.policies)
	runner := r.runner(pipe)
	name := func(handler http.Handler) http.Handler { return chain.NamingPolicy(p.policies, handler) }
	mux.Handle(chain.DesiredPattern, road.NewDesiredHandler(road.DesiredOptions{
		Policies: p.policies, Signers: signers, Runner: runner, Sequences: r.sequences, Progress: r.progress,
		Environment: s.Environment, Server: serverIDOf(s.Store), Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
	mux.Handle(chain.TrustedRootPattern, road.NewTrustedRootHandler(road.RootOptions{
		Policies: p.policies, Roots: pipe, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
	mux.Handle(chain.PeoplePattern, road.NewPeopleHandler(road.PeopleOptions{
		Policies: p.policies, Signers: signers, People: r.people, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
	approved := approvedReleases{pipe: pipe}
	mux.Handle(chain.RollbackPattern, road.NewRollbackHandler(road.RollbackOptions{
		Policies: p.policies, Signers: signers, Approved: approved, Rerun: pipe.Desired(), Sequences: r.sequences,
		Progress: r.progress, Environment: s.Environment, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
	mux.Handle(chain.ApprovedPattern, road.NewApprovedHandler(road.ApprovedOptions{
		Policies: p.policies, Approved: approved, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
	mux.Handle(chain.FixItPattern, name(fixit.Handler(r.tries, chain.NewLimiter(w.clock))))
	mux.Handle("GET "+pages.Prefix, pages.Assets(nil))
	if r.passkeys == nil {
		return
	}
	w.mountPages(mux, p, r, runner, s, pinned)
}

// mountPages mounts the pages confirmed with the server passkey: enrolment, Go live, widening and the viewing link.
func (w wiring) mountPages(mux *http.ServeMux, p chainParts, r *roadParts, runner *goLiveRunner, s egret.Settings,
	pinned egret.Pinned,
) {
	enrol := passkey.NewHandler(passkey.HandlerOptions{Verifier: r.passkeys, Limiter: chain.NewLimiter(w.clock)})
	for _, pattern := range []string{chain.PasskeyEnrolPage, chain.PasskeyEnrolPattern, chain.ChallengePattern} {
		mux.Handle(pattern, enrol)
	}
	live := golive.NewHandler(golive.Options{
		Confirmations: r.confirmed, Passkeys: r.passkeys, Diffs: r.marks, CoSigned: runner.coSigned,
		OnConfirmed: runner.confirmed, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	})
	for _, pattern := range []string{chain.GoLivePagePattern, chain.GoLivePattern, chain.GoLiveChangesPattern} {
		mux.Handle(pattern, live)
	}
	wide := widening.NewHandler(widening.Options{
		Widenings: r.widenings, Passkeys: r.passkeys, Policies: p.policies, People: r.people,
		Apply: policyapi.Apply(w.policyOptions(p, r)), Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	})
	for _, pattern := range []string{chain.WideningPagePattern, chain.WideningShowPattern, chain.WideningPattern} {
		mux.Handle(pattern, wide)
	}
	view := viewlink.NewHandler(viewlink.Options{
		Now: w.clock.Now, Keys: statementKeys(s.Store, pinned), Policies: p.policies, People: r.people,
		Diffs: r.marks, Passkeys: r.passkeys, Spent: r.spent, Limiter: chain.NewLimiter(w.clock),
		EgretOrigin: s.Env(egretOriginSetting), Server: serverName(s.Env), Counts: r.views,
	})
	mux.Handle(chain.ViewPagePattern, view)
	mux.Handle(chain.ViewPattern, view)
}

// policyOptions are the policy route's options: the store, the chain verifier, the audit log, the widenings held for
// a passkey and the people documents they are read against, and what an appended policy starts.
func (w wiring) policyOptions(p chainParts, r *roadParts) policyapi.Options {
	return policyapi.Options{
		Store: p.policies, Accept: p.accept, Clock: w.clock, Audit: p.audit, Signers: chain.NewLimiter(w.clock),
		Widenings: r.widenings, People: r.people, Appended: func(next chain.Signed) {
			if err := p.keeper.Appended(next); err != nil {
				_, _ = fmt.Fprintln(w.log, "connector: starting the team-of-two pause:", err)
			}
			r.feed.write()
		},
	}
}

// serverIDOf gives this server's id, the server fingerprint with no spaces, read from the connector state once it holds
// the server key and kept from then on: the key is made after the routes are mounted, on the first start, and never
// changes after. None while there is no key yet.
func serverIDOf(store egret.Store) func() string {
	var mu sync.Mutex
	var id string
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		if id != "" || store == nil {
			return id
		}
		if state, err := store.Load(); err == nil {
			id = egret.ServerID(state)
		}
		return id
	}
}

// serverName is this server's name in a viewing link's audience: BAORI_SERVER_NAME, else the host of its origin.
func serverName(env func(string) string) string {
	if name := env(serverSetting); name != "" {
		return name
	}
	origin, err := url.Parse(env(originSetting))
	if err != nil {
		return ""
	}
	return origin.Host
}

// statementKeys gives the Egret statement keys in force: the pinned set with the rotations this server took.
func statementKeys(store egret.Store, pinned egret.Pinned) viewlink.StatementKeys {
	return func(context.Context) ([]dsse.Key, error) {
		state, err := store.Load()
		if err != nil {
			return nil, err
		}
		return pinned.WithRotations(state.Rotations).StatementKeys(), nil
	}
}

// goLiveRunner is the desired runner the road hands uploads to: the apply pipeline's runner, keeping each production
// upload that waits for its Go live confirmation so the confirmation runs it, with no second upload.
type goLiveRunner struct {
	inner    seams.DesiredRunner
	waiting  *waitingUploads
	progress *road.Progress
}

// runner is the pipeline's desired runner with the waiting production uploads kept.
func (r *roadParts) runner(pipe *apply.Pipeline) *goLiveRunner {
	return &goLiveRunner{inner: pipe.Desired(), waiting: r.waiting, progress: r.progress}
}

// Run runs an upload and keeps it while it waits for its Go live confirmation.
func (g *goLiveRunner) Run(ctx context.Context, up seams.DesiredUpload) seams.Outcome {
	outcome := g.inner.Run(ctx, up)
	if outcome.Pending {
		g.waiting.hold(up)
	}
	return outcome
}

// confirmed runs the upload a person confirmed on the Go live page; the gate now finds the confirmation.
func (g *goLiveRunner) confirmed(ctx context.Context, c seams.Confirmation) {
	up, ok := g.waiting.take(c.ReleaseDigest)
	if !ok {
		return
	}
	outcome := g.inner.Run(ctx, up)
	g.progress.Set(up.Environment, c.ReleaseDigest, outcome.Stage)
	if outcome.Pending {
		g.waiting.hold(up)
	}
}

// coSigned is when the Touch ID approval statement of a waiting release was issued, for the Go live page.
func (g *goLiveRunner) coSigned(_ context.Context, releaseDigest string) (time.Time, bool) {
	up, ok := g.waiting.get(releaseDigest)
	if !ok || len(up.ApprovalBundle) == 0 {
		return time.Time{}, false
	}
	envelope, err := dsse.EnvelopeOfBundle(up.ApprovalBundle)
	if err != nil {
		return time.Time{}, false
	}
	payload, ok := dsse.StrictBase64(envelope.Payload)
	var statement contract.ApprovalStatement
	if !ok || json.Unmarshal(payload, &statement) != nil {
		return time.Time{}, false
	}
	issued, err := time.Parse(time.RFC3339, string(statement.IssuedAt))
	return issued, err == nil
}

// waitingUploads are the production uploads waiting for their Go live confirmation, by release digest, in memory: a
// restart forgets them and the laptop sends the release again.
type waitingUploads struct {
	mu   sync.Mutex
	held map[string]seams.DesiredUpload
}

// maxWaiting bounds the uploads kept waiting; the oldest goes first.
const maxWaiting = 8

func (u *waitingUploads) hold(up seams.DesiredUpload) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.held) >= maxWaiting {
		for digest := range u.held {
			delete(u.held, digest)
			break
		}
	}
	u.held[up.Desired.ReleaseDigest] = up
}

func (u *waitingUploads) get(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	return up, ok
}

func (u *waitingUploads) take(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	delete(u.held, digest)
	return up, ok
}

// approvedReleases are the releases a rollback may name: the uploads this server ran live and keeps, newest first.
type approvedReleases struct {
	pipe *apply.Pipeline
}

func (a approvedReleases) Last(ctx context.Context, environment string, n int) ([]seams.ApprovedRelease, error) {
	return a.pipe.Last(ctx, environment, n)
}

// feedingPeople is the people store of the road: each document stored writes the guard's policy feed again, since
// the feed carries the people documents the policy in force names.
type feedingPeople struct {
	road.PeopleFiles
	feed *feedWriter
}

func (f *feedingPeople) Put(ctx context.Context, doc seams.PeopleDocument) error {
	if err := f.PeopleFiles.Put(ctx, doc); err != nil {
		return err
	}
	f.feed.write()
	return nil
}

// roadSources are the observed-state blocks of the runtime road, with the Egret statement read from the state.
type roadSources struct {
	observe.Road
	statement func() *egret.ObservedStatement
}

// Statement is the last Egret statement the apply pipeline recorded.
func (r roadSources) Statement(context.Context) *egret.ObservedStatement {
	return r.statement()
}

// sourcesOf binds the road's observed-state blocks.
func (r *roadParts) sourcesOf(env func(string) string, p chainParts, pipe *apply.Pipeline) roadSources {
	return roadSources{Road: observe.Road{
		Policy: func(context.Context) (contract.TrustPolicy, bool) {
			current, found, err := p.current()
			return current.Policy, err == nil && found
		},
		Removals: p.keeper.RemovalsPending, Tries: r.tries.Rows, Marks: r.marks, Environments: environmentsOf(p),
		CountsPath: env(countsSetting), Stages: func(context.Context) []egret.ObservedProgress {
			return r.progress.Blocks()
		},
		Refused: func(context.Context) *egret.ObservedC9Refused { return r.c9.Block() },
	}, statement: pipe.Observed}
}

// environmentsOf lists the environments of the policy in force, whose AI mark observed state carries.
func environmentsOf(p chainParts) func(context.Context) []string {
	return func(context.Context) []string {
		current, found, err := p.current()
		if err != nil || !found {
			return nil
		}
		names := make([]string, 0, len(current.Policy.Environments))
		for name := range current.Policy.Environments {
			names = append(names, name)
		}
		slices.Sort(names)
		return names
	}
}

// settle makes final every team-of-two removal past its 72 hours, each minute, until the wiring's context ends.
func (w wiring) settle(p chainParts) {
	tick := func() {
		ctx := w.context()
		for {
			if err := p.keeper.Settle(); err != nil {
				_, _ = fmt.Fprintln(w.log, "connector: settling removals:", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(settleEvery):
			}
		}
	}
	if w.sweeps == nil {
		go tick()
		return
	}
	w.sweeps.Go(tick)
}
