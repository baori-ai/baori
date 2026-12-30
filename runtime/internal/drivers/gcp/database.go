package gcp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// The smallest Cloud SQL for PostgreSQL there is: a shared-core machine, the Enterprise edition, one zone and ten
// GiB of SSD. Google keeps no automatic pause, so the instance runs until Sleep stops it.
const (
	databaseVersion = "POSTGRES_16"
	databaseTier    = "db-f1-micro"
	databaseDisk    = "10"
	policyAlways    = "ALWAYS"
	policyNever     = "NEVER"
	iamAccount      = "CLOUD_IAM_SERVICE_ACCOUNT"
	serviceSuffix   = ".gserviceaccount.com"
)

func sqlUser(account string) string {
	return strings.TrimSuffix(account, serviceSuffix)
}

func (d *Driver) instances(n names) string {
	return "/v1/projects/" + n.project + "/instances"
}

func (d *Driver) waitSQL(ctx context.Context, n names, started operation) error {
	if started.Name == "" {
		return rest.ErrNoOperation
	}
	path := "/v1/projects/" + n.project + "/operations/" + started.Name
	return d.client(hostSQL).Wait(ctx, func(ctx context.Context) (rest.Progress, error) {
		var state struct {
			Status string `json:"status"`
			Error  *struct {
				Errors []struct {
					Code string `json:"code"`
				} `json:"errors"`
			} `json:"error"`
		}
		if _, err := d.client(hostSQL).Call(ctx, rest.Request{Method: http.MethodGet, Path: path}, &state); err != nil {
			return rest.Progress{}, err
		}
		if state.Status == "DONE" && state.Error != nil {
			return rest.Progress{}, &rest.OperationError{Provider: provider, What: "on Cloud SQL", State: "with an error"}
		}
		return rest.Progress{Done: state.Status == "DONE"}, nil
	}, poll("on Cloud SQL"))
}

func (d *Driver) sqlCall(ctx context.Context, n names, request rest.Request) error {
	var started operation
	_, err := d.client(hostSQL).Call(ctx, request, &started)
	if rest.IsStatus(err, http.StatusConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	return d.waitSQL(ctx, n, started)
}

func (d *Driver) ensureDatabase(ctx context.Context, a attached) error {
	create := rest.Request{Method: http.MethodPost, Path: d.instances(a.names), JSON: doc{
		keyName: a.database(), "region": a.region, "databaseVersion": databaseVersion,
		"settings": doc{
			"tier": databaseTier, "edition": "ENTERPRISE", "activationPolicy": policyAlways,
			"availabilityType": "ZONAL", "dataDiskSizeGb": databaseDisk, "dataDiskType": "PD_SSD",
			"userLabels": a.tags, "ipConfiguration": doc{"ipv4Enabled": true},
			"backupConfiguration":       doc{"enabled": true},
			"deletionProtectionEnabled": true,
			"databaseFlags":             []any{doc{keyName: "cloudsql.iam_authentication", "value": "on"}},
		},
	}}
	if err := d.sqlCall(ctx, a.names, create); err != nil {
		return err
	}
	user := rest.Request{
		Method: http.MethodPost, Path: d.instances(a.names) + "/" + a.database() + "/users",
		JSON: doc{keyName: sqlUser(a.account), keyType: iamAccount},
	}
	return d.sqlCall(ctx, a.names, user)
}

func (d *Driver) activation(ctx context.Context, n names, policy string) error {
	return d.setDatabase(ctx, n, doc{"activationPolicy": policy})
}

func (d *Driver) setDatabase(ctx context.Context, n names, settings doc) error {
	request := rest.Request{
		Method: http.MethodPatch, Path: d.instances(n) + "/" + n.database(), JSON: doc{"settings": settings},
	}
	var started operation
	if _, err := d.client(hostSQL).Call(ctx, request, &started); err != nil {
		return err
	}
	return d.waitSQL(ctx, n, started)
}

func unreserved(service doc) {
	child(child(service, keyTemplate), keyScaling)["minInstanceCount"] = 0
}

func ingressOf(value string) func(doc) {
	return func(service doc) { service[keyIngress] = value }
}

// Wake starts the run database, opens the front door again and resumes the tick job. It is never automatic: the
// instance stays stopped until this is called.
func (d *Driver) Wake(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	if err := d.activation(ctx, n, policyAlways); err != nil {
		return err
	}
	return errors.Join(d.update(ctx, n, ingressOf(ingressAll)), d.tickAction(ctx, n, "resume"))
}

// Sleep lets every warm copy go and stops the run database. The disk and its data stay, and so does the standing
// storage cost; it is never automatic.
func (d *Driver) Sleep(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	if err := d.update(ctx, n, unreserved); err != nil {
		return err
	}
	return d.activation(ctx, n, policyNever)
}
