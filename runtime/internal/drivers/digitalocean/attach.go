package digitalocean

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
)

type variable = map[string]any

func general(key, value string) variable {
	return variable{"key": key, "value": value, "scope": "RUN_TIME", "type": "GENERAL"}
}

func (d *Driver) port() int {
	if d.cfg.Port > 0 {
		return d.cfg.Port
	}
	return defaultPort
}

func (d *Driver) size() string {
	if d.cfg.Size != "" {
		return d.cfg.Size
	}
	return defaultSize
}

// baseVariables are the variables every app starts with: the cloud the guard runs on, so it opens its store on the
// run database and holds its wakes there, the run database as a bind variable the platform fills with the cluster's
// CA certificate beside it, TLS with the server certificate checked against that CA (verify-full), and the memory key
// as a secret the platform encrypts on this first submission.
func baseVariables(memoryKey string) []variable {
	return []variable{
		general(targetSetting, targetName),
		general("BAORI_DATABASE_URL", "${"+databaseName+".DATABASE_URL}"),
		general("BAORI_DATABASE_CA", "${"+databaseName+".CA_CERT}"),
		general("PGSSLMODE", "verify-full"),
		{"key": memoryEnv, "value": memoryKey, "scope": "RUN_TIME", "type": "SECRET"},
	}
}

// serveCommand is the service's run_command: the bootstrap in its long-running serve form. App Platform's run
// command overrides the image's entrypoint (the Lambda base's script, which would start the runtime interface
// emulator on PORT instead of the guard), and the bootstrap serves the guard on the PORT App Platform sets from
// http_port.
const serveCommand = jobrun.Bootstrap + " serve"

// The setting naming the cloud the guard runs on, and this cloud's name in it.
const (
	targetSetting = "BAORI_TARGET"
	targetName    = "digitalocean"
)

func settingVariables(settings map[string]string) []variable {
	out := []variable{}
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		out = append(out, general(key, settings[key]))
	}
	return out
}

func (d *Driver) newSpec(n names, environment drivers.Environment) (map[string]any, error) {
	repository, digest, err := d.imageOf(d.cfg.BaseImage)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBaseImage, err)
	}
	key, err := d.cfg.MemoryKey()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		fieldName: n.app(), "region": n.appRegion(),
		"services": []any{map[string]any{
			"name": serviceName, "image": imageSpec(repository, digest), "instance_count": 1,
			"instance_size_slug": d.size(), "http_port": d.port(), "run_command": serveCommand,
			"envs": append(baseVariables(key), settingVariables(environment.Settings)...),
		}},
		"databases": []any{map[string]any{
			fieldName: databaseName, "engine": "PG", "production": true, "cluster_name": n.database(),
		}},
	}, nil
}

// AttachEnvironment makes the environment's Managed PostgreSQL cluster and its app. The app starts on the base image,
// pinned by digest, and the app is made a trusted source of the database. A second call keeps what the first made, and
// never changes a setting already set. Before its first write it checks whose the environment is
// (drivercommon.Settle), and an environment already attached keeps its id.
func (d *Driver) AttachEnvironment(ctx context.Context, location drivers.LocationRef,
	environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	where, err := placeOf(location)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	if slug(environment.Name, partLimit) == "" {
		return drivers.EnvironmentRef{}, fmt.Errorf("%w: an environment needs a name", ErrLocation)
	}
	settled, err := d.owned(ctx, location, environment)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	environment = settled.Environment
	n := names{place: where, env: settled.ID}
	if err := d.claim(ctx, settled); err != nil {
		return drivers.EnvironmentRef{}, err
	}
	database, err := d.ensureDatabase(ctx, n, environment)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	held, err := d.ensureApp(ctx, n, environment)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	if err := d.trust(ctx, database.ID, held.ID); err != nil {
		return drivers.EnvironmentRef{}, err
	}
	return drivers.EnvironmentRef{Location: location, ID: n.env}, nil
}

func (d *Driver) ensureApp(ctx context.Context, n names, environment drivers.Environment) (app, error) {
	held, found, err := d.findApp(ctx, n.app())
	if err != nil {
		return app{}, err
	}
	if found {
		return held, d.addSettings(ctx, held, environment.Settings)
	}
	spec, err := d.newSpec(n, environment)
	if err != nil {
		return app{}, err
	}
	var made struct {
		App app `json:"app"`
	}
	err = d.send(ctx, http.MethodPost, "/v2/apps", map[string]any{"spec": spec, "project_id": n.project}, &made)
	if err != nil {
		return app{}, err
	}
	read, err := d.readApp(ctx, made.App.ID)
	if err != nil {
		return app{}, err
	}
	return read, d.settle(ctx, read.ID, read.building())
}

// addSettings adds the settings the service does not hold yet; one already there keeps its value.
func (d *Driver) addSettings(ctx context.Context, held app, settings map[string]string) error {
	services, _ := held.Spec["services"].([]any)
	for _, one := range services {
		service, _ := one.(map[string]any)
		if service["name"] != serviceName {
			continue
		}
		envs, _ := service["envs"].([]any)
		have := map[string]bool{}
		for _, env := range envs {
			entry, _ := env.(map[string]any)
			have[fmt.Sprint(entry["key"])] = true
		}
		added := false
		for _, key := range slices.Sorted(maps.Keys(settings)) {
			if !have[key] {
				envs, added = append(envs, general(key, settings[key])), true
			}
		}
		if !added {
			return nil
		}
		service["envs"] = envs
		return d.update(ctx, held.ID, held.Spec)
	}
	return nil
}
