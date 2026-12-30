package gcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// RegistryUser is the user name Artifact Registry takes with an access token as the password.
const RegistryUser = "oauth2accesstoken"

// RegistryAuth is what a Docker login to Artifact Registry needs: the host, the user and the access token. The token
// is never written to a Docker config file and lives only as long as the caller holds this value; the value prints,
// logs and encodes as redacted, so only Password gives it.
type RegistryAuth struct {
	Host  string
	User  string
	token string
}

const redacted = "[redacted]"

// Password is the access token, for the one login that pushes an image.
func (a RegistryAuth) Password() string { return a.token }

// String hides the token.
func (a RegistryAuth) String() string { return a.User + "@" + a.Host + " " + redacted }

// GoString hides the token.
func (a RegistryAuth) GoString() string { return a.String() }

// LogValue hides the token.
func (a RegistryAuth) LogValue() slog.Value { return slog.StringValue(a.String()) }

// MarshalJSON hides the token.
func (a RegistryAuth) MarshalJSON() ([]byte, error) { return json.Marshal(a.String()) }

// RegistryHost is the Artifact Registry host of a region.
func RegistryHost(region string) string { return region + "-docker.pkg.dev" }

// ImageRepository is the image repository an agent image of the project is pushed to, without a tag or digest.
func ImageRepository(project, region, image string) string {
	return RegistryHost(region) + "/" + project + "/" + RepositoryID + "/" + image
}

// RegistryLogin gives the credentials a push to the region's Artifact Registry uses. The token is the driver's own
// access token, fetched with the service-account key and held in memory only.
func (d *Driver) RegistryLogin(ctx context.Context, region string) (RegistryAuth, error) {
	value, err := d.tokens.Value(ctx)
	if err != nil {
		return RegistryAuth{}, err
	}
	return RegistryAuth{Host: RegistryHost(region), User: RegistryUser, token: value}, nil
}

func (d *Driver) repository(where place) string {
	return "/v1/" + where.parent() + "/repositories"
}

// CreateLocation makes the project's Artifact Registry Docker repository in the region, labelled with the location's
// tags, and leaves one that already exists as it is.
func (d *Driver) CreateLocation(ctx context.Context, location drivers.Location) (drivers.LocationRef, error) {
	where := place{project: location.Account, region: location.Region}
	ref := drivers.LocationRef{ID: where.project + ":" + where.region}
	if _, err := placeOf(ref); err != nil {
		return drivers.LocationRef{}, err
	}
	labels := labelsOf(names{place: where}, drivers.Environment{Tags: location.Tags}, nil)
	delete(labels, TagEnvironment)
	request := rest.Request{
		Method: http.MethodPost, Path: d.repository(where), Query: map[string][]string{"repositoryId": {RepositoryID}},
		JSON: doc{"format": "DOCKER", "description": "Baori agent images", keyLabels: labels},
	}
	var started operation
	_, err := d.client(hostRegistry).Call(ctx, request, &started)
	if rest.IsStatus(err, http.StatusConflict) {
		return ref, nil
	}
	if err != nil {
		return drivers.LocationRef{}, err
	}
	if started.Name == "" {
		return drivers.LocationRef{}, rest.ErrNoOperation
	}
	err = d.client(hostRegistry).GoogleOperation(ctx, "/v1/"+started.Name, poll("on Artifact Registry"))
	return ref, err
}

func (d *Driver) locationLabels(ctx context.Context, where place) (map[string]string, error) {
	var held doc
	request := rest.Request{Method: http.MethodGet, Path: d.repository(where) + "/" + RepositoryID}
	if _, err := d.client(hostRegistry).Call(ctx, request, &held); err != nil {
		return nil, err
	}
	labels := labelsIn(held)
	delete(labels, TagManaged)
	delete(labels, TagCompany)
	delete(labels, TagOwner)
	delete(labels, TagProject)
	return labels, nil
}
