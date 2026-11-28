// Package driver is the AWS driver of the B28 contract: it composes the Lambda, API Gateway, S3, DynamoDB, Secrets
// Manager and EventBridge Scheduler clients, every one signed through the one endpoint seam, into drivers.Driver.
// Every resource it creates is named from the environment and tagged, so a retried call makes one of each and
// Inventory finds them all; Remove stops what runs and keeps every piece of data.
package driver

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

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/s3"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The tags every resource the driver creates carries.
const (
	TagManaged     = "baori:managed"
	TagEnvironment = "baori:environment"
	TagCompany     = "baori:company"
)

const (
	nameLimit  = 24
	hashLength = 8
	statusOK   = "true"
)

// ErrLocation refuses a location or environment reference the driver cannot read.
var ErrLocation = errors.New("the AWS location is refused")

// Config is what the driver runs on.
type Config struct {
	// Env is the environment the endpoint seam and the customer's credentials are read from.
	Env func(string) string
	// Credentials names where the customer's credentials are read: env, or env:<PREFIX>.
	Credentials drivers.Credentials
	// Key is the customer's image signing key; nil refuses every deploy.
	Key *ecdsa.PublicKey
	// BaseImage is the image a function holds from attach until its first signed deploy. It is behind no route:
	// the front door, the WebSocket API, the schedules and the function address all reach the live alias, which
	// only a signed deploy creates.
	BaseImage string
	// Lifecycle is the object store lifecycle the customer chose; empty is s3.DefaultRules.
	Lifecycle []s3.Rule
	// Pinned gives the image digests runs of the environment still pin; nil pins nothing.
	Pinned func(ctx context.Context, environment drivers.EnvironmentRef) ([]string, error)
	// MemoryKey makes the memory key an attach stores; nil is secrets.MemoryKey.
	MemoryKey func() (string, error)
	// Log names each role the permissions boundary is attached to; nil is slog.Default().
	Log *slog.Logger
	// HTTP, Clock and Retry are the transport, the time and the backoff; nil and zero are the defaults.
	HTTP  *http.Client
	Clock scheduler.Clock
	Retry call.Retry
}

// Driver is the AWS driver.
type Driver struct {
	cfg         Config
	credentials func(string) string
}

var _ drivers.Driver = (*Driver)(nil)

// New checks the credentials source and gives the driver.
func New(cfg Config) (*Driver, error) {
	if cfg.Env == nil {
		cfg.Env = func(string) string { return "" }
	}
	if cfg.Credentials.Source == "" {
		cfg.Credentials.Source = "env"
	}
	read, err := call.Source(cfg.Credentials.Source, cfg.Env)
	if err != nil {
		return nil, err
	}
	if len(cfg.Lifecycle) == 0 {
		cfg.Lifecycle = s3.DefaultRules()
	}
	if cfg.Pinned == nil {
		cfg.Pinned = func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, nil }
	}
	if cfg.MemoryKey == nil {
		cfg.MemoryKey = secrets.MemoryKey
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Driver{cfg: cfg, credentials: read}, nil
}

func (d *Driver) client(region, host, service string) *call.Client {
	return &call.Client{
		Settings: aws.From(d.cfg.Env, region), Host: host, Service: service, Credentials: d.credentials,
		HTTP: d.cfg.HTTP, Clock: d.cfg.Clock, Retry: d.cfg.Retry,
	}
}

// place is a location read back: the account and the region.
type place struct {
	account string
	region  string
}

var (
	accountShape = regexp.MustCompile(`^[0-9]{12}$`)
	regionShape  = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
	slugDrop     = regexp.MustCompile(`[^a-z0-9]+`)
)

func placeOf(location drivers.LocationRef) (place, error) {
	account, region, _ := strings.Cut(location.ID, ":")
	if !accountShape.MatchString(account) || !regionShape.MatchString(region) {
		return place{}, fmt.Errorf("%w: %q is not <12 digit account>:<region>", ErrLocation, location.ID)
	}
	return place{account: account, region: region}, nil
}

func slug(text string) string {
	cleaned := strings.Trim(slugDrop.ReplaceAllString(strings.ToLower(text), "-"), "-")
	return strings.TrimRight(cleaned[:min(len(cleaned), nameLimit/2)], "-")
}

// EnvironmentID is the name every resource of an environment is named from: baori, the company and environment
// names, and a digest of the location, company and name, so two environments never share one.
func EnvironmentID(location drivers.LocationRef, environment drivers.Environment) string {
	sum := sha256.Sum256([]byte(location.ID + "\x00" + environment.Company + "\x00" + environment.Name))
	return "baori-" + slug(environment.Company) + "-" + slug(environment.Name) + "-" +
		hex.EncodeToString(sum[:])[:hashLength]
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
	if !strings.HasPrefix(ref.ID, "baori-") || len(ref.ID) > 48 {
		return names{}, fmt.Errorf("%w: %q is not an environment this driver attached", ErrLocation, ref.ID)
	}
	return names{place: where, env: ref.ID}, nil
}

func (n names) function() string { return n.env }
func (n names) table() string    { return n.env + "-desk" }
func (n names) bucket() string   { return n.env + "-" + n.account }
func (n names) door() string     { return n.env + "-door" }
func (n names) socket() string   { return n.env + "-socket" }
func (n names) group() string    { return n.env }
func (n names) secrets() string  { return "baori/" + n.env }

func (n names) functionARN() string {
	return "arn:aws:lambda:" + n.region + ":" + n.account + ":function:" + n.env
}

func (n names) liveARN() string { return n.functionARN() + ":live" }

func (p place) role(kind string) string { return "baori-" + kind + "-" + p.region }

func (p place) roleARN(kind string) string {
	return "arn:aws:iam::" + p.account + ":role/" + p.role(kind)
}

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
