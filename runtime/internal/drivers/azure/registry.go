package azure

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// The ARM versions the location resources are called with. The registry version is the stable one the registry
// template reference lists; the others are each resource's own REST page.
var errNoToken = errors.New("the answer holds no token")

const (
	versionGroup    = "2021-04-01"
	versionRegistry = "2025-04-01"
	versionIdentity = "2024-11-30"
	versionRole     = "2022-04-01"
	versionManaged  = "2026-07-01"
	pullRole        = "7f951dda-4ed3-4680-a7ca-43fe172d538d"
	dockerUser      = "00000000-0000-0000-0000-000000000000"
)

func query(version string) url.Values { return url.Values{"api-version": {version}} }

func (d *Driver) put(ctx context.Context, path, version string, body any) error {
	_, err := d.send(ctx, rest.Request{Method: http.MethodPut, Path: path, Query: query(version), JSON: body})
	return err
}

func (d *Driver) send(ctx context.Context, request rest.Request) (rest.Answer, error) {
	arm := d.arm()
	answer, err := arm.Do(ctx, request)
	if err != nil {
		return answer, err
	}
	return answer, arm.AzureOperation(ctx, answer, rest.Poll{What: request.Method + " " + request.Path})
}

// CreateLocation creates the location's resource group, a user-assigned identity the apps pull images with, the
// Container Registry Basic with that identity's pull role, and the managed environment on the Consumption plan, all
// tagged. Running it again changes nothing. A location is named by its subscription and region.
func (d *Driver) CreateLocation(ctx context.Context, location drivers.Location) (drivers.LocationRef, error) {
	ref := drivers.LocationRef{ID: location.Account + ":" + location.Region}
	where, err := placeOf(ref)
	if err != nil {
		return drivers.LocationRef{}, err
	}
	tags := tagsOf(names{place: where, env: keyLocation}, drivers.Environment{Tags: location.Tags})
	delete(tags, TagEnvironment)
	steps := []func() error{
		func() error {
			path := "/subscriptions/" + where.subscription + "/resourcegroups/" + where.group()
			return d.put(ctx, path, versionGroup, map[string]any{keyLocation: where.region, keyTags: tags})
		},
		func() error { return d.createIdentity(ctx, where, tags) },
		func() error { return d.createRegistry(ctx, where, tags) },
		func() error { return d.createManaged(ctx, where, tags) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return drivers.LocationRef{}, err
		}
	}
	return ref, nil
}

func (d *Driver) createIdentity(ctx context.Context, where place, tags map[string]string) error {
	path := where.path("Microsoft.ManagedIdentity", "userAssignedIdentities", where.identity())
	if err := d.put(ctx, path, versionIdentity, map[string]any{keyLocation: where.region, keyTags: tags}); err != nil {
		return err
	}
	var made struct {
		Properties struct {
			PrincipalID string `json:"principalId"`
		} `json:"properties"`
	}
	read := rest.Request{Method: http.MethodGet, Path: path, Query: query(versionIdentity)}
	if _, err := d.arm().Call(ctx, read, &made); err != nil {
		return err
	}
	return d.allowPull(ctx, where, made.Properties.PrincipalID)
}

func (d *Driver) createRegistry(ctx context.Context, where place, tags map[string]string) error {
	return d.put(ctx, where.path("Microsoft.ContainerRegistry", "registries", where.registry()), versionRegistry,
		map[string]any{
			keyLocation: where.region, keyTags: tags, "sku": map[string]string{keyName: "Basic"},
			keyProperties: map[string]any{"adminUserEnabled": false, "anonymousPullEnabled": false},
		})
}

func (d *Driver) createManaged(ctx context.Context, where place, tags map[string]string) error {
	return d.put(ctx, where.path("Microsoft.App", "managedEnvironments", where.managed()), versionManaged,
		map[string]any{keyLocation: where.region, keyTags: tags, keyProperties: map[string]any{}})
}

func (d *Driver) allowPull(ctx context.Context, where place, principal string) error {
	scope := where.path("Microsoft.ContainerRegistry", "registries", where.registry())
	name := digest12(scope + principal)
	grant := name[:8] + "-" + name[8:12] + "-4000-8000-" + digest12(principal)
	body := map[string]any{keyProperties: map[string]any{
		"roleDefinitionId": "/subscriptions/" + where.subscription + "/providers/Microsoft.Authorization/" +
			"roleDefinitions/" + pullRole,
		"principalId": principal, "principalType": "ServicePrincipal",
	}}
	err := d.put(ctx, scope+"/providers/Microsoft.Authorization/roleAssignments/"+grant, versionRole, body)
	if rest.IsStatus(err, http.StatusConflict) {
		return nil
	}
	return err
}

// Login is what a push to the location's registry signs in with: the server, the fixed user name Azure Container
// Registry expects for a token, and the registry refresh token. It lives in memory only: the token prints and logs as
// redacted, and the driver never writes a Docker config file.
type Login struct {
	Server   string
	Username string
	Refresh  rest.Token
}

func (d *Driver) registryClient(where place) *rest.Client {
	base := d.cfg.Env(KeyRegistryEndpoint)
	if base == "" {
		base = "https://" + where.server()
	}
	return d.client(base, KeyRegistryEndpoint, nil)
}

func (p place) server() string { return p.registry() + ".azurecr.io" }

func (d *Driver) registryForm(ctx context.Context, where place, path string, form url.Values) (map[string]any, error) {
	header := http.Header{}
	header.Set("Content-Type", "application/x-www-form-urlencoded")
	form.Set("service", where.server())
	var answer map[string]any
	_, err := d.registryClient(where).Call(ctx, rest.Request{
		Method: http.MethodPost, Path: path, Header: header, Body: []byte(form.Encode()),
	}, &answer)
	return answer, err
}

// RegistryLogin exchanges the customer's Microsoft Entra token for a registry refresh token, so baori deploy can push
// the agent image: the token from /oauth2/exchange of the registry's token service, as the registry's documentation
// describes. The login lasts as long as the refresh token and is never stored.
func (d *Driver) RegistryLogin(ctx context.Context, location drivers.LocationRef) (Login, error) {
	where, err := placeOf(location)
	if err != nil {
		return Login{}, err
	}
	entra, err := d.tokens.Value(ctx)
	if err != nil {
		return Login{}, err
	}
	answer, err := d.registryForm(ctx, where, "/oauth2/exchange", url.Values{
		keyGrantType: {"access_token"}, "tenant": {d.read(KeyTenant)}, "access_token": {entra},
	})
	refresh, _ := answer["refresh_token"].(string)
	if err != nil || refresh == "" {
		return Login{}, fmt.Errorf("the registry %s gave no refresh token: %w", where.server(), errOf(err))
	}
	return Login{Server: where.server(), Username: dockerUser, Refresh: rest.Token{Value: refresh}}, nil
}

// RegistryPushToken exchanges a registry login for the access token one repository's push and pull need, the bearer
// a Docker registry v2 push sends. It is held in memory only.
func (d *Driver) RegistryPushToken(
	ctx context.Context, location drivers.LocationRef, repository string,
) (rest.Token, error) {
	where, err := placeOf(location)
	if err != nil {
		return rest.Token{}, err
	}
	login, err := d.RegistryLogin(ctx, location)
	if err != nil {
		return rest.Token{}, err
	}
	answer, err := d.registryForm(ctx, where, "/oauth2/token", url.Values{
		keyGrantType: {"refresh_token"}, "scope": {"repository:" + repository + ":push,pull"},
		"refresh_token": {login.Refresh.Value},
	})
	access, _ := answer["access_token"].(string)
	if err != nil || access == "" {
		return rest.Token{}, fmt.Errorf("the registry %s gave no push token: %w", where.server(), errOf(err))
	}
	return rest.Token{Value: access}, nil
}

func errOf(err error) error {
	if err == nil {
		return errNoToken
	}
	return err
}
