package azure

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const versionPermissions = "2022-04-01"

// Needed is every control plane action the driver calls, the exact rights the customer's service principal needs on
// the subscription. A custom role with these actions and nothing else is the least privilege the driver runs on.
func Needed() []string {
	return []string{
		"Microsoft.Resources/subscriptions/resourceGroups/read",
		"Microsoft.Resources/subscriptions/resourceGroups/write",
		"Microsoft.Resources/subscriptions/resources/read",
		"Microsoft.ManagedIdentity/userAssignedIdentities/read",
		"Microsoft.ManagedIdentity/userAssignedIdentities/write",
		"Microsoft.ManagedIdentity/userAssignedIdentities/assign/action",
		"Microsoft.Authorization/roleAssignments/read", "Microsoft.Authorization/roleAssignments/write",
		"Microsoft.ContainerRegistry/registries/read", "Microsoft.ContainerRegistry/registries/write",
		"Microsoft.App/managedEnvironments/read", "Microsoft.App/managedEnvironments/write",
		"Microsoft.App/containerApps/read", "Microsoft.App/containerApps/write", "Microsoft.App/containerApps/delete",
		"Microsoft.App/containerApps/revisions/read", "Microsoft.App/containerApps/revisions/activate/action",
		"Microsoft.App/containerApps/revisions/deactivate/action",
		"Microsoft.App/jobs/read", "Microsoft.App/jobs/write", "Microsoft.App/jobs/delete",
		"Microsoft.App/jobs/start/action",
		"Microsoft.DBforPostgreSQL/flexibleServers/read", "Microsoft.DBforPostgreSQL/flexibleServers/write",
		"Microsoft.DBforPostgreSQL/flexibleServers/start/action", "Microsoft.DBforPostgreSQL/flexibleServers/stop/action",
		"Microsoft.DBforPostgreSQL/flexibleServers/firewallRules/write",
		"Microsoft.Authorization/permissions/read",
	}
}

// NeededData is every data action the push to the registry needs, held on the data side of a role.
func NeededData() []string {
	return []string{
		"Microsoft.ContainerRegistry/registries/push/write", "Microsoft.ContainerRegistry/registries/pull/read",
	}
}

type permission struct {
	Actions        []string `json:"actions"`
	NotActions     []string `json:"notActions"`
	DataActions    []string `json:"dataActions"`
	NotDataActions []string `json:"notDataActions"`
}

// matches says whether an Azure action pattern covers action: a star matches any run of characters, case does not
// matter.
func matches(pattern, action string) bool {
	pattern, action = strings.ToLower(pattern), strings.ToLower(action)
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == action
	}
	if !strings.HasPrefix(action, parts[0]) {
		return false
	}
	tail := action[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		at := strings.Index(tail, part)
		if at < 0 {
			return false
		}
		tail = tail[at+len(part):]
	}
	return strings.HasSuffix(tail, parts[len(parts)-1])
}

func anyMatch(patterns []string, action string) bool {
	for _, pattern := range patterns {
		if matches(pattern, action) {
			return true
		}
	}
	return false
}

// allowed evaluates one action the way Azure does: it is allowed when some permission entry has an action pattern
// covering it and no notAction pattern of that same entry covering it.
func allowed(entries []permission, action string, data bool) bool {
	for _, entry := range entries {
		grants, denies := entry.Actions, entry.NotActions
		if data {
			grants, denies = entry.DataActions, entry.NotDataActions
		}
		if anyMatch(grants, action) && !anyMatch(denies, action) {
			return true
		}
	}
	return false
}

func (d *Driver) permissions(ctx context.Context, subscription string) ([]permission, error) {
	var all []permission
	arm := d.arm()
	first := rest.Request{
		Method: http.MethodGet, Query: query(versionPermissions),
		Path: "/subscriptions/" + subscription + "/providers/Microsoft.Authorization/permissions",
	}
	err := arm.Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		var page struct {
			Value    []permission `json:"value"`
			NextLink string       `json:"nextLink"`
		}
		if err := answer.Decode(&page); err != nil {
			return nil, err
		}
		all = append(all, page.Value...)
		if page.NextLink == "" {
			return nil, nil
		}
		return &rest.Request{Method: http.MethodGet, Path: page.NextLink}, nil
	})
	return all, err
}

func missingOf(entries []permission) []string {
	missing := []string{}
	for _, action := range Needed() {
		if !allowed(entries, action, false) {
			missing = append(missing, action)
		}
	}
	for _, action := range NeededData() {
		if !allowed(entries, action, true) {
			missing = append(missing, action)
		}
	}
	return missing
}

// VerifyAccess signs in with the credentials from the source named, reads the permissions the service principal holds
// on the subscription from Microsoft.Authorization, evaluates their actions and notActions wildcards, and lists every
// needed action not allowed, in the order Needed gives them. A grant of every action is returned as extra.
func (d *Driver) VerifyAccess(ctx context.Context, credentials drivers.Credentials) (drivers.Access, error) {
	read, err := source(credentials.Source, d.cfg.Env)
	if err != nil {
		return drivers.Access{}, err
	}
	if read(KeySubscription) == "" {
		return drivers.Access{}, fmt.Errorf("%w: set %s", ErrCredentials, KeySubscription)
	}
	checking := withCredentials(d.cfg, read)
	entries, err := checking.permissions(ctx, read(KeySubscription))
	if err != nil {
		return drivers.Access{}, fmt.Errorf("the credentials from %s cannot be checked: %w", credentials.Source, err)
	}
	access := drivers.Access{Missing: missingOf(entries), Extra: []string{}}
	for _, entry := range entries {
		if anyMatch(entry.Actions, "*") && len(entry.NotActions) == 0 {
			access.Extra = append(access.Extra, "*")
			break
		}
	}
	return access, nil
}
