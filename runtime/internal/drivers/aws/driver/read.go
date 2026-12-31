package driver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/estimate"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
)

// The health codes.
const (
	HealthLive        = "live"
	HealthNotDeployed = "not-deployed"
	HealthMissing     = "missing"
	HealthFailed      = "failed"
)

// Health reads the function and its live alias without invoking anything, so nothing wakes.
func (d *Driver) Health(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Health, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Health{}, err
	}
	functions := d.functions(n)
	function, found, err := functions.Get(ctx, n.function())
	if err != nil || !found {
		return drivers.Health{Code: HealthMissing}, err
	}
	if function.State == "Failed" || function.Update == "Failed" {
		return drivers.Health{Code: HealthFailed}, nil
	}
	version, err := functions.Pointed(ctx, n.function())
	if err != nil {
		return drivers.Health{}, err
	}
	if version == "" {
		return drivers.Health{Code: HealthNotDeployed}, nil
	}
	return drivers.Health{Code: HealthLive, LastSeen: d.now()}, nil
}

// Metrics reads the function's settings as numbers, without invoking anything: its memory and its lanes cap, with
// -1 for no cap.
func (d *Driver) Metrics(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Metrics, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	functions := d.functions(n)
	function, found, err := functions.Get(ctx, n.function())
	if err != nil || !found {
		return drivers.Metrics{}, err
	}
	lanes, err := functions.LanesOf(ctx, n.function())
	return drivers.Metrics{"memory_mb": float64(function.MemoryMB), "lanes": float64(lanes)}, err
}

// EstimateCost gives a monthly estimate from the scaling alone. It reads nothing from the account.
func (*Driver) EstimateCost(
	_ context.Context, _ drivers.EnvironmentRef, scaling drivers.Scaling,
) (drivers.Estimate, error) {
	return estimate.Monthly(scaling), nil
}

// Inventory lists every resource of the location this driver tagged, by the tagging API.
func (d *Driver) Inventory(ctx context.Context, location drivers.LocationRef) ([]drivers.Item, error) {
	where, err := placeOf(location)
	if err != nil {
		return nil, err
	}
	tagging := d.client(where.region, "tagging", "tagging")
	items := []drivers.Item{}
	token := ""
	for {
		var page struct {
			Token    string `json:"PaginationToken"`
			Mappings []struct {
				ARN  string              `json:"ResourceARN"`
				Tags []map[string]string `json:"Tags"`
			} `json:"ResourceTagMappingList"`
		}
		err := tagging.JSON(ctx, "1.1", "ResourceGroupsTaggingAPI_20170126.GetResources", map[string]any{
			"TagFilters": []map[string]any{{"Key": TagManaged, "Values": []string{statusOK}}}, "PaginationToken": token,
		}, &page)
		if err != nil {
			return nil, err
		}
		for _, mapping := range page.Mappings {
			tags := map[string]string{}
			for _, tag := range mapping.Tags {
				tags[tag["Key"]] = tag["Value"]
			}
			items = append(items, drivers.Item{Kind: KindOf(mapping.ARN), ID: mapping.ARN, Tags: tags})
		}
		if token = page.Token; token == "" {
			return items, nil
		}
	}
}

// KindOf is the kind of a resource from its ARN: the service and, where the ARN names one, the resource type.
func KindOf(arn string) string {
	parts := strings.SplitN(arn, ":", 6)
	if len(parts) < 6 {
		return "unknown"
	}
	resource := strings.TrimPrefix(parts[5], "/")
	if at := strings.IndexAny(resource, ":/"); at > 0 {
		return parts[2] + ":" + resource[:at]
	}
	return parts[2]
}

// ErrNotStopped says Remove could not stop every running piece; the error names each piece and why. Running Remove
// again stops what is left, since a piece already gone counts as stopped.
var ErrNotStopped = errors.New("the AWS environment was not fully removed")

// Remove stops what runs (the schedules, the front door and WebSocket API, and the function) and keeps every piece of
// data: the object store, the front desk table, the secrets path with the memory key and the run database. It tries
// every piece even when one fails, and then returns what it stopped and kept with an error matching ErrNotStopped that
// names each piece it could not stop. It refuses, touching nothing, with a drivers.RunsWaitingError while a run is not
// finished, or when nobody can say, since the function's versions go with it. A run that starts while the schedules and
// doors go keeps the function, and the same call finishes later. It also cleans up after an attach that failed part
// way.
func (d *Driver) Remove(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Removed, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Removed{}, err
	}
	free := func() error {
		held, err := d.cfg.Pinned(ctx, environment)
		if err != nil {
			return err
		}
		return pins.NoneLeft(held)
	}
	if err := free(); err != nil {
		return drivers.Removed{}, err
	}
	return d.takeAway(ctx, n, free)
}

// takeAway stops every running piece of an environment and lists what stays. The function goes last, and only when free
// says so once nothing starts a run any more: a run that started meanwhile needs it.
func (d *Driver) takeAway(ctx context.Context, n names, free func() error) (drivers.Removed, error) {
	stopped, failed := d.stopStarts(ctx, n)
	if err := free(); err != nil {
		return drivers.Removed{Stopped: stopped}, errors.Join(append(failed, err)...)
	}
	function := drivers.Item{Kind: "lambda:function", ID: n.functionARN()}
	if err := d.functions(n).Delete(ctx, n.function()); err != nil {
		failed = append(failed, notStopped(function, err))
	} else {
		stopped = append(stopped, function)
	}
	kept, keptErr := d.keptData(ctx, n)
	removed := drivers.Removed{Stopped: stopped, KeptData: kept}
	if len(failed) > 0 {
		return removed, fmt.Errorf("%w: %s: %w", ErrNotStopped, n.env, errors.Join(append(failed, keptErr)...))
	}
	return removed, keptErr
}

// KeptParts names every part a removal leaves, so the same removal asked again names the same. The queues hold the
// messages that never ran and the log group its lines; the images stay in the customer's repository, which holds the
// images of every environment, so they are named by the environment.
func (d *Driver) KeptParts(ctx context.Context, environment drivers.EnvironmentRef) ([]drivers.Part, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	kept, err := d.keptData(ctx, n)
	parts := []drivers.Part{
		{Kind: "run-database", Name: n.cluster()},
		{Kind: "bucket", Name: n.bucket()},
		{Kind: "secrets-path", Name: n.secrets()},
		{Kind: "queue", Name: n.queue()},
		{Kind: "dead-letter-queue", Name: n.deadQueue()},
		{Kind: "log-group", Name: logs.FunctionGroup(n.function())},
		{Kind: "images", Name: n.env},
	}
	for _, item := range kept {
		switch item.Kind {
		case kindTable:
			parts = append(parts, drivers.Part{Kind: "front-desk", Name: n.table()})
		case kindSecret:
			parts = append(parts, drivers.Part{Kind: "encryption-key", Name: secrets.MemoryKeyID(n.secrets())})
		}
	}
	return parts, err
}

// The kinds of the kept data that may not be there.
const (
	kindTable  = "dynamodb:table"
	kindSecret = "secretsmanager:secret"
)

// keptData lists the data Remove keeps: the object store, and the front desk table and memory key that exist. A table
// or key an attach never made is not listed.
func (d *Driver) keptData(ctx context.Context, n names) ([]drivers.Item, error) {
	kept := []drivers.Item{{Kind: "s3", ID: "arn:aws:s3:::" + n.bucket()}}
	table, err := frontdesk.Client{Call: d.client(n.region, frontdesk.Service, frontdesk.Service)}.ARN(ctx, n.table())
	switch {
	case err == nil:
		kept = append(kept, drivers.Item{Kind: kindTable, ID: table})
	case !missing(err):
		return kept, err
	}
	vault := secrets.Client{Call: d.client(n.region, secrets.Service, secrets.Service)}
	key, err := vault.ARN(ctx, secrets.MemoryKeyID(n.secrets()))
	switch {
	case err == nil:
		kept = append(kept, drivers.Item{Kind: kindSecret, ID: key})
	case !missing(err):
		return kept, err
	}
	return kept, nil
}

// missing says AWS answered that the resource is not there.
func missing(err error) bool {
	return call.Is(err, "ResourceNotFoundException") || call.IsStatus(err, http.StatusNotFound)
}

func notStopped(item drivers.Item, err error) error {
	return fmt.Errorf("stopping %s %s: %w", item.Kind, item.ID, err)
}

// stopStarts stops every piece that starts a run, carrying on past a failure, and gives what it stopped and one error
// per piece it could not stop, each naming the piece.
func (d *Driver) stopStarts(ctx context.Context, n names) ([]drivers.Item, []error) {
	stopped, failed := []drivers.Item{}, []error{}
	note := func(item drivers.Item, err error) {
		if err != nil {
			failed = append(failed, notStopped(item, err))
			return
		}
		stopped = append(stopped, item)
	}
	group := d.client(n.region, "scheduler", "scheduler")
	err := group.REST(ctx, http.MethodDelete, "/schedule-groups/"+n.group(), url.Values{"clientToken": {n.group()}},
		nil, nil)
	if call.IsStatus(err, http.StatusNotFound) {
		err = nil
	}
	note(drivers.Item{Kind: "scheduler:schedule-group", ID: n.group()}, err)
	gateway := apigw.Client{Call: d.client(n.region, apigw.Service, apigw.Service)}
	for _, door := range []struct{ name, protocol string }{{n.door(), apigw.HTTP}, {n.socket(), apigw.WebSocket}} {
		api, found, err := gateway.Find(ctx, door.name, door.protocol)
		if err != nil {
			note(drivers.Item{Kind: "apigateway:api", ID: door.name}, err)
			continue
		}
		if found {
			note(drivers.Item{Kind: "apigateway:api", ID: api.ID}, gateway.Delete(ctx, api.ID))
		}
	}
	return stopped, failed
}
