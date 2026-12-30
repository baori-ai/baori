package azure

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

const (
	versionApp    = "2026-07-01"
	versionServer = "2024-08-01"
	containerName = "guard"
	defaultPort   = "8080"
	memoryStep    = 512
	maxMemoryMB   = 8192
	maxLanes      = 8
	poolSize      = "3"
	// secretDatabaseURL names the app and job secret holding the whole database url.
	secretDatabaseURL = "database-url"
)

// ErrScaling refuses scaling the driver will not apply.
// ErrNoBaseImage refuses an attach with no base image to hold until the first signed deploy.
var ErrNoBaseImage = errors.New("the Azure base image is not set")

var ErrScaling = fmt.Errorf("%w: the scaling is refused", drivers.ErrNotSupported)

// shape is what an environment's app and jobs share: the settings, the secrets, the tags, the identity and the
// managed environment.
type shape struct {
	env      []map[string]any
	secrets  []map[string]any
	tags     map[string]string
	identity string
	managed  string
}

func (s shape) assigned() map[string]any {
	return map[string]any{"type": "UserAssigned", "userAssignedIdentities": map[string]any{s.identity: map[string]any{}}}
}

func (d *Driver) exists(ctx context.Context, path, version string) (bool, error) {
	_, err := d.arm().Do(ctx, rest.Request{Method: http.MethodGet, Path: path, Query: query(version)})
	if rest.IsStatus(err, http.StatusNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (d *Driver) locatedTags(ctx context.Context, n names, environment drivers.Environment) (map[string]string, error) {
	tags := tagsOf(n, environment)
	var group struct {
		Tags map[string]string `json:"tags"`
	}
	path := "/subscriptions/" + n.subscription + "/resourcegroups/" + n.group()
	if _, err := d.arm().Call(ctx, rest.Request{Method: http.MethodGet, Path: path, Query: query(versionGroup)},
		&group); err != nil {
		return nil, err
	}
	for key, value := range group.Tags {
		if _, set := tags[key]; !set && !drivercommon.IsOwnerTag(key) {
			tags[key] = value
		}
	}
	return tags, nil
}

func settingsOf(n names, environment drivers.Environment) []map[string]any {
	values := map[string]string{
		"BAORI_TARGET": "azure", "BAORI_ENVIRONMENT": n.env, postgres.MaxOpenConnsSetting: poolSize,
		"PORT": defaultPort,
	}
	for key, value := range environment.Settings {
		if _, set := values[key]; !set {
			values[key] = value
		}
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := []map[string]any{}
	for _, key := range keys {
		out = append(out, map[string]any{keyName: key, keyValue: values[key]})
	}
	return append(out, map[string]any{keyName: postgres.DatabaseURLSetting, "secretRef": secretDatabaseURL},
		map[string]any{keyName: "BAORI_MEMORY_KEY", "secretRef": "memory-key"})
}

// databaseURL is the whole url of the environment's run database, which the guard opens its store on: the
// administrator login and password, the server's address and the default database. It is held only as an app and
// job secret, so the password is never a plain-text setting; the guard asks for a verified certificate.
func databaseURL(n names, password string) string {
	address := url.URL{
		Scheme: "postgres", User: url.UserPassword(serverLogin, password),
		Host: n.server() + ".postgres.database.azure.com:5432", Path: "/postgres",
	}
	return address.String()
}

func (d *Driver) identityID(where place) string {
	return where.path("Microsoft.ManagedIdentity", "userAssignedIdentities", where.identity())
}

func (d *Driver) registries(where place) []map[string]any {
	return []map[string]any{{"server": where.server(), keyIdentity: d.identityID(where)}}
}

// AttachEnvironment creates the environment's database server, its two jobs and its app, all tagged and each with the
// pull identity. The database administrator password and the memory key are made once and held only as app and job
// secrets, which Azure never reads back. Running it again, once the app exists, changes nothing, so a setting already
// set is never changed and the memory key is never replaced. When a step fails it gives the environment's reference
// with the error and undoes nothing: Remove on that reference stops whatever the attach made. Before its first write it
// checks whose the environment is (drivercommon.Settle), and an environment already attached keeps its id.
func (d *Driver) AttachEnvironment(
	ctx context.Context, location drivers.LocationRef, environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	settled, n, err := d.owned(ctx, location, environment)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	environment = settled.Environment
	ref := drivers.EnvironmentRef{Location: location, ID: settled.ID}
	if d.cfg.BaseImage == "" {
		return ref, fmt.Errorf("%w: set %s to Baori's runtime base image", ErrNoBaseImage, KeyBaseImage)
	}
	if err := d.claim(ctx, settled); err != nil {
		return ref, err
	}
	if found, err := d.exists(ctx, n.appPath(), versionApp); found || err != nil {
		return ref, err
	}
	tags, err := d.locatedTags(ctx, n, environment)
	if err != nil {
		return ref, err
	}
	password, key, err := d.newSecrets()
	if err != nil {
		return ref, err
	}
	s := shape{
		env: settingsOf(n, environment), tags: tags, identity: d.identityID(n.place),
		managed: n.path("Microsoft.App", "managedEnvironments", n.managed()),
		secrets: []map[string]any{
			{keyName: secretDatabaseURL, keyValue: databaseURL(n, password)}, {keyName: "memory-key", keyValue: key},
		},
	}
	if err := d.ensureServer(ctx, n, s, password); err != nil {
		return ref, err
	}
	if err := d.createJobs(ctx, n, s); err != nil {
		return ref, err
	}
	return ref, d.createApp(ctx, n, s)
}

func (d *Driver) newSecrets() (string, string, error) {
	password, err := d.cfg.Password()
	if err != nil {
		return "", "", err
	}
	key, err := d.cfg.MemoryKey()
	return password, key, err
}

func (d *Driver) createApp(ctx context.Context, n names, s shape) error {
	port, _ := strconv.Atoi(defaultPort)
	body := map[string]any{
		keyLocation: n.region, keyTags: s.tags,
		keyIdentity: s.assigned(),
		keyProperties: map[string]any{
			"environmentId": s.managed,
			keyConfiguration: map[string]any{
				"activeRevisionsMode": "Multiple", "registries": d.registries(n.place), "secrets": s.secrets,
				keyIngress: map[string]any{
					"external": true, "targetPort": port, keyTraffic: []traffic{{LatestRevision: true, Weight: 100}},
				},
			},
			keyTemplate: map[string]any{
				keyContainers: []map[string]any{{
					keyName: containerName, "image": d.cfg.BaseImage, keyCommand: jobrun.Command(), keyEnv: s.env,
					"resources": map[string]any{keyCPU: 0.5, keyMemory: "1Gi"},
				}},
				"scale": map[string]any{
					"minReplicas": 0, "maxReplicas": maxLanes,
					"rules": []map[string]any{{keyName: "http", "http": map[string]any{
						"metadata": map[string]string{"concurrentRequests": "10"},
					}}},
				},
			},
		},
	}
	return d.put(ctx, n.appPath(), versionApp, body)
}

// ApplyScaling caps the lanes as the most replicas, keeps Reserved replicas warm as the fewest, and sets the memory,
// with the vCPU Container Apps pairs with it; a zero leaves that setting as it is, except Reserved, where zero lets
// every replica sleep. SleepAfter is Container Apps' own: a replica with no traffic scales to zero. A change makes a
// new revision of the image now serving, so a rollback's choice is kept.
func (d *Driver) ApplyScaling(ctx context.Context, environment drivers.EnvironmentRef, scaling drivers.Scaling) error {
	if err := checkScaling(scaling); err != nil {
		return err
	}
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	serving, err := d.serving(ctx, n)
	if err != nil {
		return err
	}
	return d.update(ctx, n, func(template map[string]any) {
		container := containerOf(template)
		if serving.Image != "" {
			container["image"] = serving.Image
		}
		if scaling.MemoryMB > 0 {
			steps := (scaling.MemoryMB + memoryStep - 1) / memoryStep
			container["resources"] = map[string]any{
				keyCPU: float64(steps) * 0.25, keyMemory: strconv.FormatFloat(float64(steps)*0.5, 'f', -1, 64) + "Gi",
			}
		}
		scale, _ := template["scale"].(map[string]any)
		if scale == nil {
			scale = map[string]any{}
			template["scale"] = scale
		}
		if scaling.Lanes > 0 {
			scale["maxReplicas"] = scaling.Lanes
		}
		scale["minReplicas"] = scaling.Reserved
	})
}

func checkScaling(scaling drivers.Scaling) error {
	if scaling.Lanes < 0 || scaling.Reserved < 0 || scaling.MemoryMB < 0 || scaling.MemoryMB > maxMemoryMB ||
		scaling.Lanes > maxLanes || (scaling.Lanes > 0 && scaling.Reserved > scaling.Lanes) {
		return fmt.Errorf("%w: lanes %d, reserved %d and memory %d MB must be zero or more, with no more reserved "+
			"than lanes, at most %d lanes so the pools fit the database's 35 connections, and at most %d MB",
			ErrScaling, scaling.Lanes, scaling.Reserved, scaling.MemoryMB, maxLanes, maxMemoryMB)
	}
	return nil
}

func containerOf(template map[string]any) map[string]any {
	containers, _ := template[keyContainers].([]any)
	if len(containers) == 0 {
		return map[string]any{}
	}
	container, _ := containers[0].(map[string]any)
	return container
}
