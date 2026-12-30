package digitalocean

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const (
	databaseSize = "db-s-1vcpu-1gb"
	databaseURN  = "do:dbaas:"
)

type cluster struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Tags   []string `json:"tags"`
}

func (d *Driver) findDatabase(ctx context.Context, name string) (cluster, error) {
	var held cluster
	err := d.each(ctx, "/v2/databases", "databases", func(raw json.RawMessage) error {
		var one cluster
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		if one.Name == name {
			held = one
		}
		return nil
	})
	return held, err
}

// ensureDatabase finds the environment's Managed PostgreSQL cluster by name, or makes the smallest one with one node
// in the location's region and project, and waits until it is online. The database is the run database and holds the
// front desk table, so no second store is made.
func (d *Driver) ensureDatabase(ctx context.Context, n names, environment drivers.Environment) (cluster, error) {
	held, err := d.findDatabase(ctx, n.database())
	if err != nil || held.ID != "" {
		return held, err
	}
	var made struct {
		Database cluster `json:"database"`
	}
	err = d.send(ctx, http.MethodPost, "/v2/databases", map[string]any{
		fieldName: n.database(), "engine": "pg", "size": databaseSize, "region": n.region, "num_nodes": 1,
		"project_id": n.project, "tags": append([]string{TagManaged, tagEnvironment + n.env}, ownerTags(environment)...),
	}, &made)
	if err != nil {
		return cluster{}, err
	}
	return made.Database, d.api().Wait(ctx, func(ctx context.Context) (rest.Progress, error) {
		var read struct {
			Database cluster `json:"database"`
		}
		if err := d.get(ctx, "/v2/databases/"+made.Database.ID, &read); err != nil {
			return rest.Progress{}, err
		}
		return rest.Progress{Done: read.Database.Status == "online"}, nil
	}, rest.Poll{What: "the database " + n.database(), Every: d.cfg.Poll.Every, Deadline: d.cfg.Poll.Deadline})
}

type firewallRule struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// trust makes the app a trusted source of the database, the rule type app, and keeps every rule already there. With
// the rule set, only that app reaches the database. A rule already there changes nothing.
func (d *Driver) trust(ctx context.Context, databaseID, appID string) error {
	path := "/v2/databases/" + databaseID + "/firewall"
	var read struct {
		Rules []firewallRule `json:"rules"`
	}
	if err := d.get(ctx, path, &read); err != nil {
		return err
	}
	rule := firewallRule{Type: kindApp, Value: appID}
	if slices.Contains(read.Rules, rule) {
		return nil
	}
	rules := []firewallRule{}
	for _, held := range read.Rules {
		rules = append(rules, firewallRule{Type: held.Type, Value: held.Value})
	}
	return d.send(ctx, http.MethodPut, path, map[string]any{"rules": append(rules, rule)}, nil)
}
