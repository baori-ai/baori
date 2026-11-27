package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/steptests"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// openDataAPI opens the store on the Aurora cluster the config/store.ts connection names, reached through the RDS Data
// API. The endpoint comes from the one seam, empty in production; the cluster and secret ARNs, the database and the
// region come from the connection's settings. A sentence names the connection, never the endpoint or a secret.
func openDataAPI(ctx context.Context, s serving, table *connections.Table, name string) (kept, error) {
	connection, known := connectionOf(table, name)
	if !known || connection.Driver != dataapi.Name {
		return kept{}, fmt.Errorf("guard serve: config/store.ts names %s, which is not a dataapi connection in "+
			"config/connections.ts; run baori build", name)
	}
	region := settingString(connection, "region")
	cfg := dataapi.Config{
		Endpoint: aws.From(s.env, region).EndpointFor(dataapi.Service), Region: region,
		ResourceARN: settingString(connection, "resourceArn"), SecretARN: settingString(connection, "secretArn"),
		Database: settingString(connection, "database"), Env: s.env, Clock: s.clock,
	}
	if cfg.ResourceARN == "" || cfg.SecretARN == "" || cfg.Database == "" {
		return kept{}, fmt.Errorf("guard serve: the dataapi store connection %s needs resourceArn, secretArn and "+
			"database set in config/connections.ts; run baori build", name)
	}
	budget, err := resumeBudgetOf(connection, name)
	if err != nil {
		return kept{}, err
	}
	cfg.ResumeBudget = budget
	if _, err := memoryKeyOf(s); s.options.mode == engine.ModeLive && err != nil {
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
	if s.options.dev {
		api.Mount(steptests.Pattern, steptests.Handler(steptests.FileOf(s.options.plans)))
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
