package gcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// The kinds of item the driver lists, and the codes Health gives.
const (
	KindService     = "cloud-run-service"
	KindJob         = "cloud-run-job"
	KindDatabase    = "cloud-sql-instance"
	KindRepository  = "artifact-registry-repository"
	KindTick        = "cloud-scheduler-job"
	HealthLive      = "live"
	HealthNotLive   = "not-deployed"
	HealthMissing   = "missing"
	HealthFailed    = "failed"
	requestsMetric  = "run.googleapis.com/request_count"
	metricsWindow   = time.Hour
	conditionFailed = "CONDITION_FAILED"
)

type listing struct {
	host string
	path string
	key  string
	kind string
	tags func(doc) map[string]string
}

func labelled(raw doc) map[string]string { return labelsIn(raw) }

func databaseLabels(region string) func(doc) map[string]string {
	return func(raw doc) map[string]string {
		if text(raw, "region") != region {
			return nil
		}
		return labelsAt(child(raw, "settings"), "userLabels")
	}
}

func described(raw doc) map[string]string {
	out := map[string]string{}
	if body, found := strings.CutPrefix(text(raw, "description"), describedAs); found {
		_ = json.Unmarshal([]byte(body), &out)
	}
	return out
}

func (d *Driver) list(ctx context.Context, one listing) ([]drivers.Item, error) {
	items := []drivers.Item{}
	first := rest.Request{Method: http.MethodGet, Path: one.path}
	err := d.client(one.host).Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		var page doc
		if err := answer.Decode(&page); err != nil {
			return nil, err
		}
		found, _ := page[one.key].([]any)
		for _, raw := range found {
			entry, _ := raw.(doc)
			if tags := one.tags(entry); tags[TagManaged] == managedValue {
				items = append(items, drivers.Item{Kind: one.kind, ID: last(text(entry, keyName)), Tags: tags})
			}
		}
		return next(first, text(page, "nextPageToken")), nil
	})
	return items, err
}

func (d *Driver) listings(where place) []listing {
	parent := where.parent()
	return []listing{
		{hostRun, "/v2/" + parent + "/services", "services", KindService, labelled},
		{hostRun, "/v2/" + parent + "/jobs", "jobs", KindJob, labelled},
		{hostSQL, "/v1/projects/" + where.project + "/instances", "items", KindDatabase, databaseLabels(where.region)},
		{hostRegistry, "/v1/" + parent + "/repositories", "repositories", KindRepository, labelled},
		{hostScheduler, "/v1/" + parent + "/jobs", "jobs", KindTick, described},
	}
}

// Inventory lists everything the driver made in a location by labels, filtering each API's own list on this side,
// so a resource shows at once and the check needs no extra API. Data stays listed after Remove.
func (d *Driver) Inventory(ctx context.Context, ref drivers.LocationRef) ([]drivers.Item, error) {
	where, err := placeOf(ref)
	if err != nil {
		return nil, err
	}
	items := []drivers.Item{}
	for _, one := range d.listings(where) {
		found, err := d.list(ctx, one)
		if err != nil {
			return nil, err
		}
		items = append(items, found...)
	}
	return items, nil
}

// Health reads the service: live when it is ready and holds a revision, not-deployed before the first deploy,
// failed when Cloud Run reports its terminal condition failed, and missing when there is no service.
func (d *Driver) Health(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Health, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Health{}, err
	}
	service, err := d.readService(ctx, n)
	if rest.IsStatus(err, http.StatusNotFound) {
		return drivers.Health{Code: HealthMissing}, nil
	}
	switch {
	case err != nil:
		return drivers.Health{}, err
	case text(child(service, "terminalCondition"), "state") == conditionFailed:
		return drivers.Health{Code: HealthFailed}, nil
	case text(service, "latestReadyRevision") == "":
		return drivers.Health{Code: HealthNotLive}, nil
	}
	return drivers.Health{Code: HealthLive, LastSeen: d.now()}, nil
}

// Metrics reads the requests the service answered in the last hour from Cloud Monitoring, and its cap on copies,
// with -1 for no cap.
func (d *Driver) Metrics(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Metrics, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	end := d.now().UTC()
	query := map[string][]string{
		"filter":             {`metric.type="` + requestsMetric + `" AND resource.labels.service_name="` + n.env + `"`},
		"interval.startTime": {end.Add(-metricsWindow).Format(time.RFC3339)}, "interval.endTime": {end.Format(time.RFC3339)},
	}
	var series doc
	request := rest.Request{Method: http.MethodGet, Path: "/v3/projects/" + n.project + "/timeSeries", Query: query}
	if _, err := d.client(hostMonitoring).Call(ctx, request, &series); err != nil {
		return nil, err
	}
	lanes, err := d.lanesCap(ctx, n)
	return drivers.Metrics{"requests_last_hour": requestsIn(series), "max_lanes": lanes}, err
}

func requestsIn(series doc) float64 {
	total := 0.0
	list, _ := series["timeSeries"].([]any)
	for _, raw := range list {
		entry, _ := raw.(doc)
		points, _ := entry["points"].([]any)
		for _, point := range points {
			one, _ := point.(doc)
			count, _ := strconv.ParseFloat(text(child(one, "value"), "int64Value"), 64)
			total += count
		}
	}
	return total
}

func (d *Driver) lanesCap(ctx context.Context, n names) (float64, error) {
	service, err := d.readService(ctx, n)
	if err != nil {
		return 0, err
	}
	if limit, found := child(child(service, keyTemplate), keyScaling)["maxInstanceCount"].(float64); found {
		return limit, nil
	}
	return -1, nil
}

var _ drivers.OwnerChecker = (*Driver)(nil)

// ownerKeys are this cloud's labels for the shared tags the owner check reads.
func ownerKeys() map[string]string {
	return map[string]string{
		drivercommon.TagEnvironment: TagEnvironment, drivercommon.TagOwner: TagOwner, drivercommon.TagProject: TagProject,
	}
}

// CheckOwner reads whose the environment is, and writes nothing.
func (d *Driver) CheckOwner(ctx context.Context, location drivers.Location, environment drivers.Environment) error {
	_, _, err := d.owned(ctx, drivers.LocationRef{ID: location.Account + ":" + location.Region}, environment)
	return err
}

// owned checks the environment's owner on the labels of the location's resources.
func (d *Driver) owned(ctx context.Context, location drivers.LocationRef, environment drivers.Environment) (
	drivercommon.Settled, names, error,
) {
	items, err := d.Inventory(ctx, location)
	if err != nil {
		return drivercommon.Settled{}, names{}, err
	}
	for _, item := range items {
		for shared, own := range ownerKeys() {
			item.Tags[shared] = item.Tags[own]
		}
	}
	settled, err := drivercommon.Settle(items, environment, func(one drivers.Environment) string {
		return EnvironmentID(location, one)
	})
	if err != nil {
		return settled, names{}, err
	}
	n, err := namesOf(drivers.EnvironmentRef{Location: location, ID: settled.ID})
	return settled, n, err
}

// claim puts the owner's labels beside the ones the environment's database carries, when the person claimed it. A
// database not made yet is made with them.
func (d *Driver) claim(ctx context.Context, settled drivercommon.Settled, n names) error {
	for _, item := range settled.Held {
		if !settled.Claim || item.Kind != KindDatabase {
			continue
		}
		labels := maps.Clone(item.Tags)
		for shared, own := range ownerKeys() {
			delete(labels, shared)
			if value, named := drivercommon.OwnerTags(settled.Environment)[shared]; named {
				labels[own] = value
			}
		}
		return d.setDatabase(ctx, n, doc{"userLabels": labels})
	}
	return nil
}
