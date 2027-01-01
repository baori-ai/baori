package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/waking"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/compare"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
	"github.com/baori-ai/baori/runtime/internal/egret/licencefeed"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/samples"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/shadow"
)

// errNotWired is a public address about to serve with a seam left nil or a stand-in fake: the connector stops.
var errNotWired = errors.New("the connector is not wired")

// fakesPackage is the package whose Fake* types stand in for the seams in tests, never at serve time.
const fakesPackage = "/internal/egret/seams"

// optionalSeam names the fields that may be nil at serve time, each with why: the server passkey with no origin set
// (production releases and widenings then wait), the statement log, whose nil records into the connector state, and
// the pipeline's trusted root, whose nil reads the root this build ships, and its root source, whose nil reads the
// pipeline's own state (only the deploy route's pipeline reads the main one's), the run log with its nonces, nil with
// no run log folder set (the run log read is then not served), the owner mark with no approvers.json set (only a
// narrowing config version applies), and the location driver and its role with none set (every location call is
// refused).
func optionalSeam(name string) bool {
	switch name {
	case "passkeys", "Statements", "Root", "Roots", "runLogs", "nonces", "owners", "driver", "roleOf":
		return true
	}
	return false
}

// checkWired refuses to serve the public address when any part of the chain, the runtime road or the apply pipeline
// is nil or a test fake: every route then runs on the real stores, verifiers and runner. The server passkey may be
// nil only when no origin is set.
func checkWired(on public) error {
	var problems []string
	problems = append(problems, nilOrFake("chain", reflect.ValueOf(on.chain))...)
	if on.road == nil || on.pipe == nil {
		return fmt.Errorf("%w: the runtime road or the apply pipeline is missing", errNotWired)
	}
	problems = append(problems, nilOrFake("road", reflect.ValueOf(on.road).Elem())...)
	problems = append(problems, nilOrFake("road", reflect.ValueOf(on.road.unblockParts))...)
	problems = append(problems, nilOrFake("pipeline", reflect.ValueOf(on.pipe).Elem())...)
	if on.road.passkeys == nil && on.road.origin != "" {
		problems = append(problems, "road.passkeys")
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", errNotWired, strings.Join(problems, ", "))
	}
	return nil
}

// nilOrFake names every pointer, interface, map or func field of a struct that is nil or holds a seams fake. The
// pipeline's unexported fields are its own state, made as it runs, so they are left out.
func nilOrFake(owner string, value reflect.Value) []string {
	var problems []string
	for i := range value.NumField() {
		field := value.Type().Field(i)
		if !field.IsExported() && owner == "pipeline" {
			continue
		}
		if problem := problemOf(value.Field(i), field.Name); problem != "" {
			problems = append(problems, owner+"."+problem)
		}
	}
	return problems
}

// problemOf names a field that is nil and not optional, or holds a fake; empty when it is wired.
func problemOf(field reflect.Value, name string) string {
	switch field.Kind() { //nolint:exhaustive // only the kinds that can be nil or hold a fake
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Func:
	default:
		return ""
	}
	switch {
	case field.IsNil() && optionalSeam(name), !field.IsNil() && !isFake(field):
		return ""
	case field.IsNil():
		return name
	default:
		return name + " is a fake"
	}
}

// isFake says whether a field holds one of the seams package's Fake* types.
func isFake(field reflect.Value) bool {
	held := field.Type()
	if field.Kind() == reflect.Interface {
		held = field.Elem().Type()
	}
	for held.Kind() == reflect.Pointer {
		held = held.Elem()
	}
	return strings.HasSuffix(held.PkgPath(), fakesPackage) && strings.HasPrefix(held.Name(), "Fake")
}

// The settings of the config versions and the location gate on this server.
const (
	// approversSetting is the guard's approvers.json, on a volume both share: the owner mark a widening config
	// version needs is read from it on every call. Unset, nobody is the owner, so only a narrowing applies.
	approversSetting = "BAORI_APPROVERS_FILE"
	// locationDriverSetting names the driver the location gate creates locations with: aws, or unset for none, when
	// every location call is refused location-driver-failed once its signature and policy are checked.
	locationDriverSetting = "BAORI_LOCATION_DRIVER"
	// locationCompanySetting is the company the environments the location gate attaches belong to.
	locationCompanySetting = "BAORI_LOCATION_COMPANY"
	// imageKeySetting holds the customer's cosign public key, which checks every image before it runs.
	imageKeySetting = "BAORI_IMAGE_KEY"
	// credentialsEnv says the AWS driver reads its credentials from the environment.
	credentialsEnv = "env"
)

// unblockParts are the parts of the config versions, the location gate and the licence feed: the applied config
// versions, the owner mark (nil with no approvers.json set), the location requests used, the location driver and the
// driver of each gate call over the customer's role (both nil with none set) with its company, whether it has no key
// to check an image with, the keys Egret signs gate requests with, and the feed that hands each licence a sync reply
// relays to the licence renewer.
type unblockParts struct {
	applied    *settings.Store
	owners     settings.Owners
	places     *location.NonceFiles
	driver     drivers.Driver
	roleOf     func(context.Context, location.Place) (drivers.Driver, error)
	company    string
	noImageKey bool
	gateKeys   location.GateKeys
	licences   *licencefeed.Feed
}

// partsOf opens the run log, the config, location and licence parts, and the erase parts of the road.
func (w wiring) partsOf(env func(string) string, dir string, r *roadParts) error {
	w.runLogOf(env, dir, r)
	var err error
	if r.unblockParts, err = w.unblockOf(env, dir); err != nil {
		return err
	}
	return w.eraseOf(env, dir, r)
}

// noAppliedDir is the warning the connector gives once as it starts when BAORI_APPLIED_DIR is not set.
const noAppliedDir = "connector: " + settings.AppliedDirSetting + " is not set, so the config versions this server " +
	"applies are kept in the connector's own folder, where the guard does not read them. Set " +
	settings.AppliedDirSetting + " to the same folder on the connector and the guard."

// unblockOf opens the config, location and licence parts under the connector's folder, with the applied config
// versions in the applied settings folder the guard reads (settings.AppliedDir). A location driver it does not know,
// or an applied settings folder it cannot make, stops the connector with a sentence naming the setting. With no
// BAORI_APPLIED_DIR it warns once that the guard does not see the applied settings.
func (w wiring) unblockOf(env func(string) string, dir string) (unblockParts, error) {
	applied := settings.AppliedDir(env, dir)
	if env(settings.AppliedDirSetting) == "" {
		_, _ = fmt.Fprintln(w.log, noAppliedDir)
	}
	if err := os.MkdirAll(applied, 0o700); err != nil {
		return unblockParts{}, fmt.Errorf("the applied settings folder (%s) could not be made: %w",
			settings.AppliedDirSetting, err)
	}
	u := unblockParts{
		applied: &settings.Store{Dir: applied}, places: &location.NonceFiles{Dir: dir},
		company: env(locationCompanySetting),
	}
	if path := env(approversSetting); path != "" {
		u.owners = settings.ApproversOwners(approvers.File{Path: path})
	}
	switch target := env(locationDriverSetting); target {
	case "":
	case awsdriver.Target:
		if err := w.awsGate(env, &u); err != nil {
			return unblockParts{}, err
		}
	default:
		return unblockParts{}, fmt.Errorf("set %s to %s or leave it unset; %q is not a location driver",
			locationDriverSetting, awsdriver.Target, target)
	}
	clock := licence.NewClock(w.clock.Now, licence.FolderFrom(env).Dir)
	u.licences = licencefeed.New(licence.RenewerFrom(env, clock), w.logf)
	return u, nil
}

// noImageKey is the warning a gate with no image key gives once as it starts.
const noImageKey = "connector: " + imageKeySetting + " is not set, so this gate refuses every deploy. Set it to your " +
	"cosign public key and start the connector again."

// awsGate binds the AWS location driver with the key every image is checked with, for the connector's own calls and
// for the calls made under the customer's role. A key that cannot be read stops the connector. With none it starts and
// warns once: a deploy is refused and every other call works.
func (w wiring) awsGate(env func(string) string, u *unblockParts) error {
	key, err := egretpins.ImageKey(egret.Secret(env, imageKeySetting))
	if err != nil {
		return fmt.Errorf("the image key (%s) cannot be read: %w", imageKeySetting, err)
	}
	if u.noImageKey = key.ID == ""; u.noImageKey {
		_, _ = fmt.Fprintln(w.log, noImageKey)
	}
	asked := &waking.Board{}
	aws, err := awsdriver.ForDeploy(env, key, credentialsEnv)
	if err != nil {
		return fmt.Errorf("the location driver could not start: %w", err)
	}
	u.driver, u.roleOf = aws, location.RoleDriver(assume.Role{
		ARN: egret.Secret(env, assume.KeyRoleARN), ExternalID: egret.Secret(env, assume.KeyExternalID), Env: env,
	}, func(assumed func(string) string) (drivers.Driver, error) {
		made, err := awsdriver.ForDeploy(assumed, key, credentialsEnv)
		if made != nil {
			made.WakingOn(asked)
		}
		return made, err
	})
	return nil
}

// roadPatterns is the one list of the runtime road's routes. mountRoad mounts each one the road serves on this
// server behind the refusal hook; a route the road mounts and this list leaves out is never served, and the wired
// route test fails on it.
func roadPatterns() []string {
	return slices.Concat([]string{
		chain.DesiredPattern, chain.TrustedRootPattern, chain.PeoplePattern, chain.RollbackPattern,
		chain.ApprovedPattern, chain.PullPattern, chain.RunLogPattern, chain.FixItPattern, chain.ConfigPattern,
		chain.LocationPattern, chain.LocationEnvironmentPattern, chain.LocationDeployPattern,
		chain.LocationOperationsPattern, chain.PasskeyEnrolPage, chain.PasskeyEnrolPattern,
		chain.ChallengePattern, chain.GoLivePagePattern, chain.GoLivePattern, chain.WideningPagePattern,
		chain.WideningShowPattern, chain.WideningPattern, chain.ViewPagePattern, chain.ViewPattern,
		chain.ComparePagePattern, chain.ComparePattern, chain.SamplesPagePattern, chain.SamplesPattern,
	}, erase.Patterns())
}

// wildcard is one {name} of a route pattern.
var wildcard = regexp.MustCompile(`\{[^}]+\}`)

// served says whether mux routes a request for the pattern to the pattern itself.
func served(mux *http.ServeMux, pattern string) bool {
	method, path, _ := strings.Cut(pattern, " ")
	request, err := http.NewRequestWithContext(context.Background(), method, wildcard.ReplaceAllString(path, "x"),
		http.NoBody)
	if err != nil {
		return false
	}
	_, got := mux.Handler(request)
	return got == pattern
}

// mountConfig mounts the config version route: a version is fitted to the code settings of the release serving its
// environment, a widening needs the owner's key, and its sequence is kept with the desired state's sequences, apart.
func (w wiring) mountConfig(mux *http.ServeMux, on public, signers roadseams.PolicySigners) {
	r := on.road
	mux.Handle(chain.ConfigPattern, road.NewConfigHandler(road.ConfigOptions{
		Policies: on.chain.policies, Signers: signers, Code: servingCode(releasesOf(on)), Owners: r.owners,
		Sequences: r.sequences, Applied: r.applied, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
}

// mountCompare mounts the comparison and samples pages over the viewing link's own options.
func mountCompare(mux *http.ServeMux, views viewlink.Options, s egret.Settings) {
	diff := compare.NewHandler(compare.Options{
		View: views, Releases: compare.DirReleases{Dir: dirOf(s.Env), Serving: servingOf(s.Store)},
		SettingsOf: settings.CodeSettingsOf,
	})
	mux.Handle(chain.ComparePagePattern, diff)
	mux.Handle(chain.ComparePattern, diff)
	runs := samples.NewHandler(samples.Options{View: views, Dir: s.Env(shadow.DirSetting)})
	mux.Handle(chain.SamplesPagePattern, runs)
	mux.Handle(chain.SamplesPattern, runs)
}

// releasesOf is the releases the road kept, the one serving this server's environment first.
func releasesOf(on public) compare.DirReleases {
	return compare.DirReleases{Dir: on.pipe.Dir, Serving: servingOf(on.settings.Store)}
}

// servingOf gives the release digest serving an environment, from the desired state this server applied.
func servingOf(store egret.Store) func(environment string) string {
	return func(environment string) string {
		if current := apply.Current(store); current.Environment == environment {
			return current.ReleaseDigest
		}
		return ""
	}
}

// servingCode gives the code settings an agent's code declares in the release serving the environment, read from the
// verified release the road kept. No release, or an agent the release does not hold, is not found.
func servingCode(releases compare.Releases) road.CodeSettings {
	return func(ctx context.Context, agent, environment string) (contract.CodeSettings, bool, error) {
		kept, err := releases.List(ctx, environment)
		if err != nil || len(kept) == 0 {
			return contract.CodeSettings{}, false, err
		}
		code, refusal := settings.CodeSettingsOf(kept[0].Payload, agent)
		return code, refusal == nil, nil
	}
}

// awsNames gives the names of what the AWS driver makes for an attached environment, as the location answer names them.
func awsNames(place drivers.LocationRef, environment drivers.EnvironmentRef) []location.Resource {
	made := awsdriver.Names(place, environment)
	names := make([]location.Resource, 0, len(made))
	for _, one := range made {
		names = append(names, location.Resource{Kind: one.Kind, Name: one.Name})
	}
	return names
}
