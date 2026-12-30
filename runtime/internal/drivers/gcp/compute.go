package gcp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The settings a service starts with: the one-hour request ceiling Cloud Run allows, so WebSockets and streams last
// as long as Google lets them, the default concurrency, and a cap on copies until scaling is applied.
const (
	requestTimeout  = "3600s"
	concurrency     = 80
	defaultMaxLanes = 10
	defaultMemory   = "1Gi"
	socketName      = "cloudsql"
	socketDir       = "/cloudsql"
	// ConnectionSetting and UserSetting name the settings that tell the runtime where its run database is.
	ConnectionSetting = "BAORI_GCP_SQL_CONNECTION"
	UserSetting       = "BAORI_GCP_SQL_USER"
	// targetSetting names the cloud the guard runs on, so it opens its store over the socket and holds its wakes in
	// the run database.
	targetSetting = "BAORI_TARGET"
	targetName    = "gcp"
)

// ErrScaling refuses scaling the driver will not apply.
var ErrScaling = fmt.Errorf("%w: the scaling is refused", drivers.ErrNotSupported)

// ErrNoBaseImage refuses an attach with no image to start the service from.
var ErrNoBaseImage = errors.New("no base image is set; set Config.BaseImage to an image that listens on PORT")

type attached struct {
	names
	tags    map[string]string
	account string
}

func settingsOf(environment drivers.Environment, n names, user string) []any {
	merged := map[string]string{ConnectionSetting: n.connection(), UserSetting: user, targetSetting: targetName}
	for key, value := range environment.Settings {
		if _, reserved := merged[key]; !reserved {
			merged[key] = value
		}
	}
	list := []any{}
	for _, key := range slices.Sorted(maps.Keys(merged)) {
		list = append(list, doc{keyName: key, "value": merged[key]})
	}
	return list
}

func (d *Driver) serviceBody(a attached, environment drivers.Environment) doc {
	return doc{
		keyLabels: a.tags, keyIngress: ingressAll, keyInvoker: true,
		keyTraffic: []any{doc{keyType: trafficLatest, keyPercent: 100}},
		keyTemplate: doc{
			"serviceAccount": a.account, "timeout": requestTimeout, "maxInstanceRequestConcurrency": concurrency,
			keyScaling: doc{"minInstanceCount": 0, "maxInstanceCount": defaultMaxLanes},
			"volumes":  []any{doc{keyName: socketName, "cloudSqlInstance": doc{"instances": []string{a.connection()}}}},
			"containers": []any{doc{
				"image": d.cfg.BaseImage, keyCommand: jobrun.Command(),
				keyEnv:         settingsOf(environment, a.names, sqlUser(a.account)),
				"resources":    doc{"limits": doc{"cpu": "1", "memory": defaultMemory}},
				"volumeMounts": []any{doc{keyName: socketName, "mountPath": socketDir}},
			}},
		},
	}
}

func (d *Driver) ensureService(ctx context.Context, a attached, environment drivers.Environment) error {
	if d.cfg.BaseImage == "" {
		return ErrNoBaseImage
	}
	var started operation
	request := rest.Request{
		Method: http.MethodPost, Path: "/v2/" + a.parent() + "/services", Query: map[string][]string{"serviceId": {a.env}},
		JSON: d.serviceBody(a, environment),
	}
	_, err := d.client(hostRun).Call(ctx, request, &started)
	if rest.IsStatus(err, http.StatusConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	return d.waitRun(ctx, started)
}

// AttachEnvironment makes the environment's resources, each named from the environment and labelled, and leaves any
// that already exist as they are, so a retried attach makes one of each and a later attach changes no setting. Before
// its first write it checks whose the environment is (drivercommon.Settle), and one already attached keeps its id.
func (d *Driver) AttachEnvironment(
	ctx context.Context, location drivers.LocationRef, environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	where, err := placeOf(location)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	account, err := d.runAs()
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	settled, n, err := d.owned(ctx, location, environment)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	environment = settled.Environment
	inherited, err := d.locationLabels(ctx, where)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	a := attached{names: n, tags: labelsOf(n, environment, inherited), account: account}
	ref := drivers.EnvironmentRef{Location: location, ID: n.env}
	steps := []func() error{
		func() error { return d.claim(ctx, settled, n) },
		func() error { return d.ensureDatabase(ctx, a) },
		func() error { return d.ensureService(ctx, a, environment) },
		func() error { return d.ensureJobs(ctx, ref, d.cfg.BaseImage) },
		func() error { return d.ensureTick(ctx, a) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return drivers.EnvironmentRef{}, err
		}
	}
	return ref, nil
}

func setImage(reference string) func(doc) {
	return func(service doc) {
		container(service)["image"] = reference
		service[keyTraffic] = []any{doc{keyType: trafficLatest, keyPercent: 100}}
	}
}

// Deploy checks the image's signature against the customer's key before any call, then moves the service to the
// image by digest, waits for the long-running operation, and moves the jobs to the same image. Earlier revisions are
// never removed, so every revision a run pins is kept and listed.
func (d *Driver) Deploy(
	ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	if err := imagesig.CheckImage(d.cfg.Key, image.Repository, image.Digest, image.Payload, image.Signature); err != nil {
		return drivers.Release{}, err
	}
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	reference := image.Repository + "@" + image.Digest
	if err := d.update(ctx, n, setImage(reference)); err != nil {
		return drivers.Release{}, err
	}
	if err := d.ensureJobs(ctx, environment, reference); err != nil {
		return drivers.Release{}, err
	}
	kept, err := d.kept(ctx, environment, image.Digest)
	return drivers.Release{Digest: image.Digest, Kept: kept}, err
}

func (d *Driver) kept(ctx context.Context, environment drivers.EnvironmentRef, current string) ([]string, error) {
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil || len(pinned) == 0 {
		return []string{}, err
	}
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	held, err := d.revisions(ctx, n)
	kept := []string{}
	for _, one := range held {
		digest := digestOf(one.image)
		if digest != current && slices.Contains(pinned, digest) && !slices.Contains(kept, digest) {
			kept = append(kept, digest)
		}
	}
	return kept, err
}

func checkScaling(scaling drivers.Scaling) error {
	return drivercommon.CheckScaling(scaling, ErrScaling)
}

func scaled(scaling drivers.Scaling) func(doc) {
	return func(service doc) {
		limits := child(child(container(service), "resources"), "limits")
		counts := child(child(service, keyTemplate), keyScaling)
		counts["minInstanceCount"] = scaling.Reserved
		if scaling.Lanes > 0 {
			counts["maxInstanceCount"] = scaling.Lanes
		}
		if scaling.MemoryMB > 0 {
			limits["memory"] = strconv.Itoa(scaling.MemoryMB) + "Mi"
		}
	}
}

// ApplyScaling caps the copies, sets the memory and keeps the reserved copies warm; a zero lanes or memory leaves
// that setting as it is, and a zero reserved lets every copy sleep. SleepAfter is Cloud Run's own: a copy sleeps
// when idle.
func (d *Driver) ApplyScaling(ctx context.Context, environment drivers.EnvironmentRef, scaling drivers.Scaling) error {
	if err := checkScaling(scaling); err != nil {
		return err
	}
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	return d.update(ctx, n, scaled(scaling))
}
