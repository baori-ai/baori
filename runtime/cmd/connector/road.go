package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/fixit"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/golive"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
	"github.com/baori-ai/baori/runtime/internal/egret/widening"
	"github.com/baori-ai/baori/runtime/internal/runlog"
)

// The settings of the runtime road on this server.
const (
	// originSetting is this server's own HTTPS origin, the relying party of its passkeys. Unset, no passkey page is
	// served: a production release and a widening policy then wait, since nobody can confirm them.
	originSetting = "BAORI_CONNECTOR_ORIGIN"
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
	// trustDigestSetting is the digest of the one first trust policy this server may enrol over the policy route;
	// unset, every first policy upload is refused with first-policy-no-setting.
	trustDigestSetting = "BAORI_TRUST_POLICY_DIGEST"
	// brandSetting picks the product name the page footer shows from the fixed brand list.
	brandSetting = "BAORI_BRAND"
	// runLogSetting is the run log folder the guard writes on a volume both share; unset, no run log is served.
	runLogSetting = "BAORI_RUN_LOG_DIR"
	// runLogNoncesFile is the file under the connector folder the spent run log read nonces live in.
	runLogNoncesFile = "run-log-nonces.json"
)

// roadParts are the runtime road's parts on this server's state volume: the people documents, the road's sequences
// and progress, the failed-try counter, the Go live confirmations, the widenings held, the server passkey (nil with no
// origin set), the spent viewing links, what the trimmed C9 refused, the policy feed, the pulled releases, the run log
// with its spent read nonces (both nil with no run log folder set), the first policy digest setting, the releases the
// apply pipeline and the location gate refused, and the parts of the config versions, the location gate and the
// licence feed (see unblockParts).
type roadParts struct {
	people    *feedingPeople
	sequences *road.Sequences
	progress  *road.Progress
	tries     *fixit.Counter
	confirmed *golive.Store
	widenings *widening.Store
	passkeys  *passkey.Verifier
	spent     *viewlink.SpentLinks
	views     *viewlink.Counts
	c9        *apply.C9Refused
	feed      *feedWriter
	waiting   *waitingUploads
	pulled    *road.Pulled
	runLogs   *runlog.Store
	nonces    *runlog.Nonces
	erase     *eraseParts
	origin    string
	first     string
	releases  *observe.Releases
	unblockParts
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
	first, err := firstDigestOf(env)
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
		waiting: &waitingUploads{held: map[string]seams.DesiredUpload{}}, origin: env(originSetting),
		pulled: &road.Pulled{Dir: dir}, first: first, releases: observe.NewReleases(w.clock),
	}
	if err := w.partsOf(env, dir, r); err != nil {
		return nil, err
	}
	if err := w.passkeysOf(dir, parts, r); err != nil {
		return nil, err
	}
	return r, nil
}

// passkeysOf opens the server passkey for this server's origin; with no origin set none is served.
func (w wiring) passkeysOf(dir string, parts chainParts, r *roadParts) error {
	if r.origin == "" {
		_, _ = fmt.Fprintf(w.log, "connector: %s is unset, so no passkey page is served and production releases and "+
			"widening policies wait\n", originSetting)
		return nil
	}
	var err error
	r.passkeys, err = passkey.New(passkey.Options{
		Dir: dir, Origin: r.origin, Persons: personsOf(parts), Now: w.clock.Now, Log: w.logger(),
	})
	if err != nil {
		return fmt.Errorf("set %s to this server's own https origin, such as https://server.example.com: %w",
			originSetting, err)
	}
	return nil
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

// mountRoad mounts the runtime road on the public mux. The road's routes are built on the road's own mux, then each
// route of the one list roadPatterns that the road serves on this server is mounted on the public mux behind the
// refusal hook, so a refusal before the runner reaches observed state. The shell's assets are mounted as they are.
func (w wiring) mountRoad(mux *http.ServeMux, on public) {
	inner := http.NewServeMux()
	w.mountRoutes(inner, on)
	for _, pattern := range roadPatterns() {
		if served(inner, pattern) {
			mux.Handle(pattern, road.WithOnRefuse(inner, on.refused))
		}
	}
	mux.Handle("GET "+pages.Prefix, pages.Assets(nil))
}

// mountRoutes mounts desired state, trusted roots, people documents, rollback, the approved releases, the pull, the
// signed run log read, the signed erase, the fix-it count, the config versions and the location gate, and, with a
// server passkey, the enrol, Go live, widening, viewing link, comparison and samples pages. Every road reply names
// the policy in force. The desired route alone also takes a desired state a stored CI key of the policy signed.
func (w wiring) mountRoutes(mux *http.ServeMux, on public) {
	p, r, pipe, s := on.chain, on.road, on.pipe, on.settings
	signers := r.gateKeys.NowhereElse(policyapi.Signers(p.policies))
	runner := r.runner(pipe)
	name := func(handler http.Handler) http.Handler { return chain.NamingPolicy(p.policies, handler) }
	mux.Handle(chain.DesiredPattern, road.NewDesiredHandler(road.DesiredOptions{
		Policies: p.policies, Signers: r.gateKeys.NowhereElse(policyapi.WithCIKeys(p.policies, signers)), Runner: runner,
		Sequences: r.sequences, Progress: r.progress, Pulled: r.pulled, Environment: s.Environment,
		Server: serverIDOf(s.Store), Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
		Walls: &gate.Walls{Now: w.clock.Now}, Keyless: road.Keyless(pipe, w.clock.Now),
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
		Pulled: r.pulled, Progress: r.progress, Audit: p.audit, Environment: s.Environment, Now: w.clock.Now,
		Limiter: chain.NewLimiter(w.clock),
	}))
	mux.Handle(chain.ApprovedPattern, road.NewApprovedHandler(road.ApprovedOptions{
		Policies: p.policies, Approved: approved, Pulled: r.pulled, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
	mux.Handle(chain.PullPattern, road.NewPullHandler(road.PullOptions{
		Policies: p.policies, Signers: signers, Approved: approved, Pulled: r.pulled, Audit: p.audit,
		Environment: s.Environment, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
		Tell: w.locationOptions(on, signers).TellPulled,
	}))
	w.mountRunLog(mux, p, r, s.Environment)
	w.mountErase(mux, p, r, approved, s.Environment)
	mux.Handle(chain.FixItPattern, name(fixit.Handler(r.tries, chain.NewLimiter(w.clock))))
	w.mountConfig(mux, on, signers)
	w.mountLocations(mux, on, signers)
	if r.passkeys == nil {
		return
	}
	w.mountPages(mux, p, r, runner, s, on.pinned)
}

// mountPages mounts the pages confirmed with the server passkey: enrolment, Go live, widening, and the viewing link
// with its comparison and samples pages, which share one spent-link store, one limiter and one view count.
func (w wiring) mountPages(mux *http.ServeMux, p chainParts, r *roadParts, runner *goLiveRunner, s egret.Settings,
	pinned egret.Pinned,
) {
	enrol := passkey.NewHandler(passkey.HandlerOptions{Verifier: r.passkeys, Limiter: chain.NewLimiter(w.clock)})
	for _, pattern := range []string{chain.PasskeyEnrolPage, chain.PasskeyEnrolPattern, chain.ChallengePattern} {
		mux.Handle(pattern, enrol)
	}
	live := golive.NewHandler(golive.Options{
		Confirmations: r.confirmed, Passkeys: r.passkeys, Facts: runner.facts(p), CoSigned: runner.coSigned,
		OnConfirmed: runner.confirmed, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	})
	for _, pattern := range []string{chain.GoLivePagePattern, chain.GoLivePattern} {
		mux.Handle(pattern, live)
	}
	wide := widening.NewHandler(widening.Options{
		Widenings: r.widenings, Passkeys: r.passkeys, Policies: p.policies, People: r.people,
		Apply: policyapi.Apply(w.policyOptions(p, r)), Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	})
	for _, pattern := range []string{chain.WideningPagePattern, chain.WideningShowPattern, chain.WideningPattern} {
		mux.Handle(pattern, wide)
	}
	views := viewlink.Options{
		Now: w.clock.Now, Keys: statementKeys(s.Store, pinned), Policies: p.policies, People: r.people,
		Passkeys: r.passkeys, Spent: r.spent, Limiter: chain.NewLimiter(w.clock), Log: w.logger(),
		EgretOrigin: s.Env(egretOriginSetting), Server: serverid.Name(s.Env), Counts: r.views,
	}
	view := viewlink.NewHandler(views)
	mux.Handle(chain.ViewPagePattern, view)
	mux.Handle(chain.ViewPattern, view)
	mountCompare(mux, views, s)
}

// policyOptions are the policy route's options: the store, the chain verifier, the audit log, the widenings held for
// a passkey and the people documents they are read against, and what an appended policy starts.
func (w wiring) policyOptions(p chainParts, r *roadParts) policyapi.Options {
	return policyapi.Options{
		Store: p.policies, Accept: p.accept, Clock: w.clock, Audit: p.audit, Signers: chain.NewLimiter(w.clock),
		Widenings: r.widenings, People: r.people, First: p.chain.First, FirstDigest: r.first,
		Appended: func(next chain.Signed) {
			if err := p.keeper.Appended(next); err != nil {
				_, _ = fmt.Fprintln(w.log, "connector: starting the team-of-two pause:", err)
			}
			r.feed.write()
			policySigned(r.tries, next, w.log)
		},
	}
}

// policySigned ends the fix loop's wait on a person for each environment a newly signed policy names: the person acted
// on the policy that refused the try (A-18). A policy that cannot be read here clears nothing.
func policySigned(tries *fixit.Counter, next chain.Signed, log io.Writer) {
	parser, err := policy.New()
	if err != nil {
		return
	}
	trust, err := parser.Parse(next.Payload)
	if err != nil {
		return
	}
	if err := tries.PolicySigned(context.Background(), slices.Collect(maps.Keys(trust.Environments))); err != nil {
		_, _ = fmt.Fprintln(log, "connector: ending the fix loop's wait on a person:", err)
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
