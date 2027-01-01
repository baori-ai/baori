package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/server/waking"
	"github.com/baori-ai/baori/runtime/internal/steptests"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/postgres/cloudsql"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/subjects"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

// The function settings the AWS driver's attach gives each environment for its own run database
// (driver.SettingRunDatabase*, kept equal by a test, so the guard binary does not take in the driver). They hold ARNs
// and a name, never a secret.
const (
	runDatabaseARNSetting       = "BAORI_RUN_DATABASE_ARN"
	runDatabaseSecretARNSetting = "BAORI_RUN_DATABASE_SECRET_ARN" //nolint:gosec // a setting's name, not a credential
	runDatabaseNameSetting      = "BAORI_RUN_DATABASE_NAME"
)

// openDataAPI opens the store on the Aurora cluster the config/store.ts connection names, reached through the RDS Data
// API. The endpoint comes from the one seam, empty in production; the cluster and secret ARNs, the database and the
// region come from the connection's settings, and each of the three left empty there falls back to the run database
// setting the environment's attach gave the function. A sentence names the connection, never the endpoint or a secret.
func openDataAPI(ctx context.Context, s serving, table *connections.Table, name string) (kept, error) {
	connection, known := connectionOf(table, name)
	if !known || connection.Driver != dataapi.Name {
		return kept{}, fmt.Errorf("guard serve: config/store.ts names %s, which is not a dataapi connection in "+
			"config/connections.ts; run baori build", name)
	}
	region := settingString(connection, "region")
	cfg := dataapi.Config{
		Endpoint: aws.From(s.env, region).EndpointFor(dataapi.Service), Region: region,
		ResourceARN: orSetting(s, settingString(connection, "resourceArn"), runDatabaseARNSetting),
		SecretARN:   orSetting(s, settingString(connection, "secretArn"), runDatabaseSecretARNSetting),
		Database:    orSetting(s, settingString(connection, "database"), runDatabaseNameSetting),
		Env:         s.env, Clock: s.clock,
	}
	if cfg.ResourceARN == "" || cfg.SecretARN == "" || cfg.Database == "" {
		return kept{}, fmt.Errorf("guard serve: the dataapi store connection %s needs resourceArn, secretArn and "+
			"database set in config/connections.ts, or %s, %s and %s set on the function; run baori build", name,
			runDatabaseARNSetting, runDatabaseSecretARNSetting, runDatabaseNameSetting)
	}
	budget, err := resumeBudgetOf(connection, name)
	if err != nil {
		return kept{}, err
	}
	cfg.ResumeBudget = budget
	if _, err := memoryKeyOf(s); s.options.Mode == engine.ModeLive && err != nil {
		return kept{}, fmt.Errorf("guard serve: the store connection %s is on the Data API, and %s cannot be read "+
			"(%w); set it to the same 32 random bytes as 64 hex digits on every host, since each host would otherwise "+
			"seal the stored run inputs under its own key file and no other host could open them", name,
			memoryrules.KeyEnv, err)
	}
	opened, err := dataapi.Open(ctx, name, cfg)
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return keptOf(s, opened, dataapi.Name, name)
}

// awakeOf waits for the store of this guard to wake, or is nil for one that never pauses.
func awakeOf(s serving) waking.Awake {
	if s.kept == nil {
		return nil
	}
	pausing, ok := s.kept.Store.(interface {
		Awake(ctx context.Context, within time.Duration) error
	})
	if !ok {
		return nil
	}
	return pausing.Awake
}

// resumeBudgetKey is the optional dataapi connection setting that sets how long a statement is retried while the
// cluster resumes from an auto-pause, in whole seconds.
const resumeBudgetKey = "resumeBudgetSeconds"

// resumeBudgetOf reads resumeBudgetSeconds when the guard starts: absent is zero, which the store takes as
// dataapi.DefaultResumeBudget, and a value that is not a positive whole number of seconds is refused, naming the
// connection and the setting. No upper bound is set: the Lambda function timeout caps the wait.
func resumeBudgetOf(connection connections.Connection, name string) (time.Duration, error) {
	raw, there := connection.Settings[resumeBudgetKey]
	if !there {
		return 0, nil
	}
	seconds, ok := raw.(float64)
	if !ok || seconds <= 0 || seconds != math.Trunc(seconds) || seconds > float64(math.MaxInt64/int64(time.Second)) {
		return 0, fmt.Errorf("guard serve: the dataapi store connection %s sets %s to %v; it is a positive whole "+
			"number of seconds, or unset for %v; run baori build", name, resumeBudgetKey, raw,
			dataapi.DefaultResumeBudget)
	}
	return time.Duration(seconds) * time.Second, nil
}

// orSetting is the connection's value, or the named function setting when the connection leaves it empty.
func orSetting(s serving, value, setting string) string {
	if value != "" {
		return value
	}
	return envOf(s)(setting)
}

// settingString reads a connection setting as a string, or empty when it is absent or another type.
func settingString(connection connections.Connection, key string) string {
	if value, ok := connection.Settings[key].(string); ok {
		return value
	}
	return ""
}

// phased gives the subjects service the parts of every version 14 table.
func phased(service *subjects.Service, phase *phasehwire.Wired) *subjects.Service {
	if phase != nil {
		service.Parts = phase.Parts
	}
	return service
}

// mountRest mounts the sign-in extras and the phase H routes on the server, then watches the routes for a reload.
func mountRest(s serving, api *server.Server, extra framewire.Wired, phase *phasehwire.Wired, front *door.Door,
	routes *entries.Source, plans *server.Plans, e *engine.Engine,
) {
	extra.Mount(api)
	if s.options.Dev {
		api.Mount(steptests.Pattern, steptests.Handler(steptests.FileOf(s.options.Plans)))
	}
	if phase != nil {
		phase.Serving(agentsOf(plans))
		phase.Mount(api, mountingOf(s, front, routes, plans, e))
	}
	watchRoutes(s, routes)
}

func agentsOf(plans *server.Plans) func() []string {
	return func() []string {
		names := []string{}
		for _, agent := range plans.Agents() {
			names = append(names, agent.Agent)
		}
		return names
	}
}

// mountingOf is what the phase H routes take from the guard: its webhook door and routes, its front desk, and its
// engine and plans, which Momo's teach entry and every replay run on.
func mountingOf(s serving, front *door.Door, routes *entries.Source, plans *server.Plans, e *engine.Engine,
) phasehwire.Mounting {
	return phasehwire.Mounting{
		Receiver: front, Route: phasehwire.WebhookOf(routes.Table), Desk: deskIn(s), Env: s.env, Version: version,
		Running: phasehwire.Running{Engine: e, Plans: plans.Lookup},
	}
}

// cloudDatabase is the name a cloud install's run database goes by in the log and in every sentence, never its url.
const cloudDatabase = "run-database"

// openCloud opens the run database of a cloud install whose image declared no store: the whole url in
// BAORI_DATABASE_URL, as the Azure and DigitalOcean drivers give it, else on Google Cloud the Cloud SQL socket as the
// IAM database user with a metadata token as the password. When BAORI_DATABASE_CA holds the database's CA
// certificate, as the DigitalOcean driver binds it, the server's certificate is checked against it (verify-full) and
// a CA that cannot be read refuses the start. Its front desk is the store's own table, as on any
// Postgres store.
func openCloud(ctx context.Context, s serving) (kept, error) {
	env := envOf(s)
	if address := env(postgres.DatabaseURLSetting); address != "" {
		ca := env(postgres.DatabaseCASetting)
		return openPostgresWith(s, cloudDatabase, func(pool postgres.Pool) (*postgres.Store, error) {
			if ca != "" {
				return postgres.OpenTrusting(ctx, cloudDatabase, address, pool, ca)
			}
			return postgres.Open(ctx, cloudDatabase, address, pool)
		})
	}
	connection, user := env(cloudsql.ConnectionSetting), env(cloudsql.UserSetting)
	if env("BAORI_TARGET") != targetGoogle || connection == "" || user == "" {
		return kept{}, fmt.Errorf("guard serve: this cloud install has no run database; set %s to the database's "+
			"whole url as a secret, or on Google Cloud set %s and %s, as the driver's attach does",
			postgres.DatabaseURLSetting, cloudsql.ConnectionSetting, cloudsql.UserSetting)
	}
	tokens, err := cloudsql.NewTokens(env, nowOf(s))
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return openPostgresWith(s, cloudDatabase, func(pool postgres.Pool) (*postgres.Store, error) {
		return postgres.OpenSignedIn(ctx, cloudDatabase, cloudsql.Address(connection, user), pool, tokens.Password)
	})
}

// openPostgresWith opens a Postgres store through open, after the memory key check a live guard on Postgres needs,
// with the pool limits the environment sets.
func openPostgresWith(s serving, name string, open func(postgres.Pool) (*postgres.Store, error)) (kept, error) {
	if _, err := memoryKeyOf(s); s.options.Mode == engine.ModeLive && err != nil {
		return kept{}, fmt.Errorf("guard serve: the store connection %s is Postgres, and %s cannot be read (%w); set "+
			"it to the same 32 random bytes as 64 hex digits on every host, since each host would otherwise seal the "+
			"stored run inputs under its own key file and no other host could open them", name, memoryrules.KeyEnv, err)
	}
	pool, err := postgres.PoolFrom(envOf(s))
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	opened, err := open(pool)
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return keptOf(s, opened, postgres.Name, name)
}

// tableParts is a SQL store that gives the parts a table of its own is built on.
type tableParts interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

// heldOf builds the held wakes table on the store serve opened, made once on a cloud install, and gives it with the
// scheduler that arms wakes into it.
func heldOf(ctx context.Context, s serving) (*heldtable.Table, wakes.Scheduler, error) {
	var parts tableParts
	if s.kept != nil {
		parts, _ = s.kept.months.(tableParts)
	}
	if parts == nil {
		return nil, nil, errors.New("guard: --wakes held needs the embedded or Postgres store, as its wakes are rows " +
			"in the store; declare a store in config/store.ts and build again")
	}
	db, tx, q := parts.TableParts()
	dialect := heldtable.Embedded(db, tx, q)
	if s.kept.kind == postgres.Name {
		dialect = heldtable.Postgres(db, tx, q)
	}
	table := heldtable.New(dialect)
	if err := table.Ensure(ctx); err != nil {
		return nil, nil, fmt.Errorf("guard: %w", err)
	}
	return table, held.Scheduler{Store: table, Now: nowOf(s)}, nil
}

// tickHeld fires every held wake that is due once, as guard wake --due does, and logs the tally.
func tickHeld(ctx context.Context, s serving, fire held.Fire) error {
	tally, err := held.Ticker{Store: s.held, Fire: fire, Now: nowOf(s), Logger: s.logger}.Tick(ctx)
	s.logger.Info("held wakes fired", slog.Any("tally", tally))
	if err != nil {
		return fmt.Errorf("guard wake --due: %w", err)
	}
	return nil
}

// startHeldTicker fires the held wakes every minute in serve on DigitalOcean, where the one always-on process is the
// only one that runs; Azure and Google Cloud fire them from their due job.
func startHeldTicker(ctx context.Context, owner *sync.WaitGroup, s serving, e *engine.Engine, api *server.Server) {
	if s.held == nil || envOf(s)(keyedwire.TargetSetting) != keyedwire.TargetDigitalOcean {
		return
	}
	ticker := held.Ticker{Store: s.held, Fire: handlerOf(s, e, api).Handle, Now: nowOf(s), Logger: s.logger}
	owner.Go(func() { ticker.Loop(ctx, s.clock, held.Every) })
}

// wakesModeOf is the --wakes guard wake runs under unless told: held where the guard holds its wakes in its store,
// eventbridge anywhere else.
func wakesModeOf(env func(string) string) string {
	if keyedwire.HeldTarget(env) {
		return wakesHeld
	}
	return wakesEventBridge
}

// startHeld builds the held wakes table under --wakes held, and arms every wake into it.
func startHeld(ctx context.Context, s *serving) error {
	if s.options.Wakes != wakesHeld {
		return nil
	}
	table, scheduler, err := heldOf(ctx, *s)
	if err != nil {
		return err
	}
	s.held = table
	if s.wakes == nil {
		s.wakes = scheduler
	}
	if !s.waking {
		s.rearm = make(chan struct{}, 1)
	}
	return nil
}
