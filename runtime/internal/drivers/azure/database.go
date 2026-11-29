package azure

import (
	"context"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const (
	versionControl = "2026-10-01"
	serverSKU      = "Standard_B1ms"
	serverTier     = "Burstable"
	serverVersion  = "16"
	serverStorage  = 32
	serverLogin    = "baori"
)

// ensureServer makes the environment's PostgreSQL Flexible Server on the smallest Burstable size with public access,
// TLS enforced by Azure and one firewall rule that lets Azure services in, or, when the server already exists, only
// sets the new administrator password. It never deletes or replaces the server, so the data stays.
func (d *Driver) ensureServer(ctx context.Context, n names, s shape, password string) error {
	found, err := d.exists(ctx, n.serverPath(), versionServer)
	if err != nil {
		return err
	}
	if found {
		_, err = d.send(ctx, rest.Request{
			Method: http.MethodPatch, Path: n.serverPath(), Query: query(versionServer),
			JSON: map[string]any{keyProperties: map[string]any{"administratorLoginPassword": password}},
		})
		return err
	}
	body := map[string]any{
		keyLocation: n.region, keyTags: s.tags,
		"sku": map[string]string{keyName: serverSKU, "tier": serverTier},
		keyProperties: map[string]any{
			"version": serverVersion, "createMode": "Create", "administratorLogin": serverLogin,
			"administratorLoginPassword": password, "storage": map[string]any{"storageSizeGB": serverStorage},
			"network":          map[string]any{"publicNetworkAccess": "Enabled"},
			"backup":           map[string]any{"backupRetentionDays": 7, "geoRedundantBackup": "Disabled"},
			"highAvailability": map[string]any{"mode": "Disabled"},
		},
	}
	if err := d.put(ctx, n.serverPath(), versionServer, body); err != nil {
		return err
	}
	rule := map[string]any{keyProperties: map[string]any{"startIpAddress": "0.0.0.0", "endIpAddress": "0.0.0.0"}}
	return d.put(ctx, n.serverPath()+"/firewallRules/AllowAzureServices", versionServer, rule)
}

func (d *Driver) serverAction(ctx context.Context, n names, action string) error {
	_, err := d.send(ctx, rest.Request{
		Method: http.MethodPost, Path: n.serverPath() + "/" + action, Query: query(versionControl),
	})
	return err
}

// Wake starts the environment's database server when it is stopped, and waits until it is ready. A server that is
// already running counts as woken. It is never called automatically: Azure has no database that resumes by itself.
func (d *Driver) Wake(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	err = d.serverAction(ctx, n, "start")
	if rest.IsCode(err, "ServerIsNotStopped") {
		return nil
	}
	return err
}

// Sleep stops the environment's database server, which keeps every byte of it and bills no compute, and waits until it
// has stopped. It is never called automatically, and Azure starts the server again by itself after seven days.
func (d *Driver) Sleep(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	return d.serverAction(ctx, n, "stop")
}
