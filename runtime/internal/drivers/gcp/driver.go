// Package gcp is the Google Cloud driver of the B28 contract. It runs a Baori runtime in the customer's own project:
// Cloud Run services and jobs, Cloud SQL for PostgreSQL over the built-in unix socket, Artifact Registry, and Cloud
// Scheduler for the one repeating job that ticks the held wakes. Every call is plain HTTPS through the shared REST
// client in drivers/rest, signed in with a service-account key held in memory only; there is no Google client library.
// Every resource carries labels, so Inventory finds them all, and the driver never sends a DELETE, so Remove stops what
// runs and keeps every piece of data.
package gcp

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// EndpointKey is the environment key of the one endpoint seam. Empty in production means each Google API's own host;
// set means that address verbatim for every API, which is how a test reaches a fake.
const EndpointKey = "BAORI_DRIVERS_GCP_ENDPOINT"

// The labels every resource the driver creates carries, and the Artifact Registry repository of a location.
const (
	TagManaged     = "baori-managed"
	TagEnvironment = "baori-environment"
	TagCompany     = "baori-company"
	RepositoryID   = "baori"
	managedValue   = "true"
	provider       = "Google Cloud"
)

const (
	hostRun        = "https://run.googleapis.com"
	hostSQL        = "https://sqladmin.googleapis.com"
	hostScheduler  = "https://cloudscheduler.googleapis.com"
	hostRegistry   = "https://artifactregistry.googleapis.com"
	hostResource   = "https://cloudresourcemanager.googleapis.com"
	hostMonitoring = "https://monitoring.googleapis.com"
	hostToken      = "https://oauth2.googleapis.com" //nolint:gosec // a public address, not a credential
	pollEvery      = 3 * time.Second
	pollDeadline   = 20 * time.Minute
	slugLimit      = 12
	hashLength     = 8
	labelLimit     = 63
)

// ErrLocation refuses a location or environment reference the driver cannot read.
var ErrLocation = errors.New("the Google Cloud location is refused")

// Config is what the driver runs on.
type Config struct {
	// Env is the environment the endpoint seam and the customer's key are read from.
	Env func(string) string
	// Credentials names where the service-account key is read: env, or env:<PREFIX>.
	Credentials drivers.Credentials
	// Project is the project the access check runs in; empty reads the key's own project.
	Project string
	// RunAs is the service account the services and jobs run as; empty is the key's own account.
	RunAs string
	// Key is the customer's image signing key; nil refuses every deploy.
	Key *ecdsa.PublicKey
	// BaseImage is what a service and its jobs run from attach until the first signed deploy.
	BaseImage string
	// Pinned gives the image digests runs of the environment still pin; nil pins nothing.
	Pinned func(ctx context.Context, environment drivers.EnvironmentRef) ([]string, error)
	// Held keeps the wakes in the run database; nil makes Schedule and Unschedule say they are not supported.
	Held wakes.Scheduler
	// HTTP, Clock and Retry are the transport, the time and the backoff; nil and zero are the defaults.
	HTTP  *http.Client
	Clock scheduler.Clock
	Retry rest.Retry
}

// Driver is the Google Cloud driver.
type Driver struct {
	cfg    Config
	read   func(string) string
	tokens *rest.Tokens
}

var _ drivers.Driver = (*Driver)(nil)

// New checks the credentials source and gives the driver. It reads no value until a call is signed.
func New(cfg Config) (*Driver, error) {
	if cfg.Env == nil {
		cfg.Env = func(string) string { return "" }
	}
	if cfg.Credentials.Source == "" {
		cfg.Credentials.Source = sourceEnv
	}
	if cfg.Pinned == nil {
		cfg.Pinned = func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, nil }
	}
	read, err := reader(cfg.Credentials.Source, cfg.Env)
	if err != nil {
		return nil, err
	}
	d := &Driver{cfg: cfg, read: read}
	d.tokens = &rest.Tokens{Fetch: d.fetch, Clock: cfg.Clock}
	return d, nil
}

func (d *Driver) now() time.Time {
	if d.cfg.Clock == nil {
		return scheduler.SystemClock{}.Now()
	}
	return d.cfg.Clock.Now()
}

func (d *Driver) plain(host string) *rest.Client {
	base := host
	if override := d.cfg.Env(EndpointKey); override != "" {
		base = override
	}
	return &rest.Client{
		Provider: provider, Base: base, EndpointKey: EndpointKey, HTTP: d.cfg.HTTP, Clock: d.cfg.Clock,
		Retry: d.cfg.Retry,
	}
}

func (d *Driver) client(host string) *rest.Client {
	client := d.plain(host)
	client.Tokens = d.tokens
	return client
}

func poll(what string) rest.Poll {
	return rest.Poll{What: what, Every: pollEvery, Deadline: pollDeadline}
}

type place struct {
	project string
	region  string
}

var (
	projectShape = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	regionShape  = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]+$`)
	slugDrop     = regexp.MustCompile(`[^a-z0-9]+`)
	labelDrop    = regexp.MustCompile(`[^a-z0-9_-]+`)
)

func placeOf(location drivers.LocationRef) (place, error) {
	project, region, _ := strings.Cut(location.ID, ":")
	if !projectShape.MatchString(project) || !regionShape.MatchString(region) {
		return place{}, fmt.Errorf("%w: %q is not <project id>:<region>", ErrLocation, location.ID)
	}
	return place{project: project, region: region}, nil
}

func (p place) parent() string { return "projects/" + p.project + "/locations/" + p.region }

func slug(text string) string {
	cleaned := strings.Trim(slugDrop.ReplaceAllString(strings.ToLower(text), "-"), "-")
	return strings.TrimRight(cleaned[:min(len(cleaned), slugLimit)], "-")
}

// EnvironmentID is the name every resource of an environment is named from: baori, the company and environment
// names, and a digest of the location, company and name, so two environments never share one.
func EnvironmentID(location drivers.LocationRef, environment drivers.Environment) string {
	sum := sha256.Sum256([]byte(location.ID + "\x00" + environment.Company + "\x00" + environment.Name))
	return "baori-" + slug(environment.Company) + "-" + slug(environment.Name) + "-" +
		hex.EncodeToString(sum[:])[:hashLength]
}

type names struct {
	place
	env string
}

func namesOf(ref drivers.EnvironmentRef) (names, error) {
	where, err := placeOf(ref.Location)
	if err != nil {
		return names{}, err
	}
	if !strings.HasPrefix(ref.ID, "baori-") || len(ref.ID) > 48 {
		return names{}, fmt.Errorf("%w: %q is not an environment this driver attached", ErrLocation, ref.ID)
	}
	return names{place: where, env: ref.ID}, nil
}

func (n names) service() string        { return n.parent() + "/services/" + n.env }
func (n names) job(kind string) string { return n.parent() + "/jobs/" + n.env + "-" + kind }
func (n names) tick() string           { return n.parent() + "/jobs/" + n.env + "-tick" }
func (n names) database() string       { return n.env + "-db" }
func (n names) connection() string {
	return n.project + ":" + n.region + ":" + n.database()
}

func label(text string) string {
	cleaned := labelDrop.ReplaceAllString(strings.ToLower(text), "_")
	return cleaned[:min(len(cleaned), labelLimit)]
}

func labelsOf(n names, environment drivers.Environment, inherited map[string]string) map[string]string {
	out := map[string]string{}
	for _, tags := range []map[string]string{inherited, environment.Tags} {
		for key, value := range tags {
			out[label(key)] = label(value)
		}
	}
	out[TagManaged], out[TagEnvironment] = managedValue, n.env
	if environment.Company != "" {
		out[TagCompany] = label(environment.Company)
	}
	return out
}

func last(name string) string {
	return name[strings.LastIndex(name, "/")+1:]
}
