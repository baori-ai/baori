package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/engine"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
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
