// Package azure is the Azure driver of the B28 contract: it composes Azure Resource Manager, Microsoft Entra and the
// registry's token service, all over plain HTTPS through the shared drivers/rest client, into drivers.Driver. The
// agent runs as an Azure Container Apps app on the Consumption plan, long runs and wakes run as Container Apps jobs,
// the run database is Azure Database for PostgreSQL Flexible Server, and the images live in an Azure Container Registry
// Basic. Every resource is named from the environment and tagged, so a retried call makes one of each and Inventory
// finds them all; Remove stops what runs and keeps every piece of data.
package azure

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The tags every resource the driver creates carries.
const (
	TagManaged     = "baori:managed"
	TagEnvironment = "baori:environment"
	TagCompany     = "baori:company"
)

// The settings the driver reads from the guard's environment: the three endpoint seams, empty in production.
const (
	KeyEndpoint         = "BAORI_DRIVERS_AZURE_ENDPOINT"
	KeyLoginEndpoint    = "BAORI_DRIVERS_AZURE_LOGIN_ENDPOINT"
	KeyRegistryEndpoint = "BAORI_DRIVERS_AZURE_REGISTRY_ENDPOINT"
	KeyBaseImage        = "BAORI_AZURE_BASE_IMAGE"
)

// The JSON keys of the Azure Resource Manager bodies the driver writes.
const (
	keyName          = "name"
	keyProperties    = "properties"
	keyLocation      = "location"
	keyTags          = "tags"
	keyConfiguration = "configuration"
	keyIngress       = "ingress"
	keyTraffic       = "traffic"
	keyTemplate      = "template"
	keyContainers    = "containers"
	keyEnv           = "env"
	keyCPU           = "cpu"
	keyIdentity      = "identity"
	keyValue         = "value"
	keyGrantType     = "grant_type"
	keyParallelism   = "parallelism"
	keyCron          = "cronExpression"
	keyMemory        = "memory"
	keyCompletion    = "replicaCompletionCount"
	sourceEnv        = "env"
)

const (
	nameSlug   = 6
	hashLength = 8
	statusOK   = "true"
)

// ErrLocation refuses a location or environment reference the driver cannot read.
var ErrLocation = errors.New("the Azure location is refused")

// Config is what the driver runs on.
type Config struct {
	// Env is the environment the endpoint seams and the customer's credentials are read from.
	Env func(string) string
	// Credentials names where the customer's credentials are read: env, or env:<PREFIX>.
	Credentials drivers.Credentials
	// Key is the customer's image signing key; nil refuses every deploy.
	Key *ecdsa.PublicKey
	// BaseImage is the image an app and its jobs hold from attach until the first signed deploy. It is the one image
	// the driver runs without a signature check, so it must be Baori's own runtime base image.
	BaseImage string
	// Pinned gives the image digests runs of the environment still pin; nil pins nothing.
	Pinned func(ctx context.Context, environment drivers.EnvironmentRef) ([]string, error)
	// Held arms and cancels held wakes in the run database; nil makes Schedule and Unschedule say not supported.
	Held wakes.Scheduler
	// MemoryKey and Password make the memory key and the database administrator password an attach stores as app
	// secrets; nil reads random bytes.
	MemoryKey, Password func() (string, error)
	// Log takes one line per retried call; nil is slog.Default().
	Log *slog.Logger
	// HTTP, Clock and Retry are the transport, the time and the backoff; nil and zero are the defaults.
	HTTP  *http.Client
	Clock scheduler.Clock
	Retry rest.Retry
}

// Driver is the Azure driver.
type Driver struct {
	cfg    Config
	read   func(string) string
	tokens *rest.Tokens
}

var _ drivers.Driver = (*Driver)(nil)

// New checks the credentials source and gives the driver. It reads no credential value until a call is made.
func New(cfg Config) (*Driver, error) {
	if cfg.Env == nil {
		cfg.Env = func(string) string { return "" }
	}
	if cfg.Credentials.Source == "" {
		cfg.Credentials.Source = sourceEnv
	}
	read, err := source(cfg.Credentials.Source, cfg.Env)
	if err != nil {
		return nil, err
	}
	if cfg.Pinned == nil {
		cfg.Pinned = func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, nil }
	}
	if cfg.MemoryKey == nil {
		cfg.MemoryKey = randomSecret
	}
	if cfg.Password == nil {
		cfg.Password = randomSecret
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return withCredentials(cfg, read), nil
}

func (d *Driver) now() time.Time {
	if d.cfg.Clock == nil {
		return scheduler.SystemClock{}.Now()
	}
	return d.cfg.Clock.Now()
}

func (d *Driver) client(base, key string, tokens *rest.Tokens) *rest.Client {
	return &rest.Client{
		Provider: "Azure", Base: base, EndpointKey: key, Tokens: tokens, HTTP: d.cfg.HTTP, Clock: d.cfg.Clock,
		Retry: d.cfg.Retry, Logger: d.cfg.Log,
	}
}

func (d *Driver) arm() *rest.Client {
	base := d.cfg.Env(KeyEndpoint)
	if base == "" {
		base = "https://management.azure.com"
	}
	return d.client(base, KeyEndpoint, d.tokens)
}

var (
	subscriptionShape = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	regionShape       = regexp.MustCompile(`^[a-z0-9]{3,30}$`)
	slugDrop          = regexp.MustCompile(`[^a-z0-9]+`)
)

// place is a location read back: the subscription and the region.
type place struct {
	subscription string
	region       string
}

func placeOf(location drivers.LocationRef) (place, error) {
	subscription, region, _ := strings.Cut(location.ID, ":")
	if !subscriptionShape.MatchString(subscription) || !regionShape.MatchString(region) {
		return place{}, fmt.Errorf("%w: %q is not <subscription id>:<region>", ErrLocation, location.ID)
	}
	return place{subscription: strings.ToLower(subscription), region: region}, nil
}

func (p place) group() string    { return "baori-" + p.region }
func (p place) registry() string { return "baori" + digest12(p.subscription+"\x00"+p.region) }
func (p place) identity() string { return "baori-pull-" + p.region }
func (p place) managed() string  { return "baori-" + p.region }

func (p place) path(provider, kind, name string) string {
	return "/subscriptions/" + p.subscription + "/resourceGroups/" + p.group() + "/providers/" + provider + "/" + kind +
		"/" + name
}

func digest12(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:12]
}

func slug(text string) string {
	cleaned := strings.Trim(slugDrop.ReplaceAllString(strings.ToLower(text), "-"), "-")
	return strings.TrimRight(cleaned[:min(len(cleaned), nameSlug)], "-")
}

// EnvironmentID is the name every resource of an environment is named from: baori, the company and environment
// names, and a digest of the location, company and name, so two environments never share one. It is at most 28
// characters, so the app and its two jobs stay inside the 32 Azure allows.
func EnvironmentID(location drivers.LocationRef, environment drivers.Environment) string {
	sum := sha256.Sum256([]byte(location.ID + "\x00" + environment.Company + "\x00" + environment.Name))
	parts := []string{"baori"}
	for _, part := range []string{slug(environment.Company), slug(environment.Name)} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(append(parts, hex.EncodeToString(sum[:])[:hashLength]), "-")
}

// names are the resources of one environment.
type names struct {
	place
	env string
}

func namesOf(ref drivers.EnvironmentRef) (names, error) {
	where, err := placeOf(ref.Location)
	if err != nil {
		return names{}, err
	}
	if !strings.HasPrefix(ref.ID, "baori-") || len(ref.ID) > 28 {
		return names{}, fmt.Errorf("%w: %q is not an environment this driver attached", ErrLocation, ref.ID)
	}
	return names{place: where, env: ref.ID}, nil
}

func (n names) app() string    { return n.env }
func (n names) dueJob() string { return n.env + "-due" }
func (n names) runJob() string { return n.env + "-run" }
func (n names) server() string { return n.env + "-db" }

func (n names) appPath() string { return n.path("Microsoft.App", "containerApps", n.app()) }
func (n names) serverPath() string {
	return n.path("Microsoft.DBforPostgreSQL", "flexibleServers", n.server())
}

func (n names) jobPath(job string) string { return n.path("Microsoft.App", "jobs", job) }

func tagsOf(n names, environment drivers.Environment) map[string]string {
	tags := maps.Clone(environment.Tags)
	if tags == nil {
		tags = map[string]string{}
	}
	tags[TagManaged], tags[TagEnvironment] = statusOK, n.env
	if environment.Company != "" {
		tags[TagCompany] = environment.Company
	}
	return tags
}
