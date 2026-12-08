// Package digitalocean is the DigitalOcean driver of the B28 contract. It speaks plain HTTPS to the DigitalOcean API
// at https://api.digitalocean.com/v2 through the shared drivers/rest client, never an SDK. The agent runs as one App
// Platform service component whose image comes from the DigitalOcean Container Registry pinned by digest, the run
// database and the front desk table are a Managed PostgreSQL cluster, and one DigitalOcean Project per location
// holds the inventory. One instance always runs, so wakes tick from the guard's own loop, and Sleep and Wake say
// they are not supported. Remove never deletes the database. The sources, read on 28 November 2026, are listed in
// docs/drivers/digitalocean.md.
package digitalocean

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The names the driver reads from the environment, and the hosts it reaches.
const (
	Provider            = "DigitalOcean"
	EndpointKey         = "BAORI_DRIVERS_DIGITALOCEAN_ENDPOINT"
	TokenKey            = "DIGITALOCEAN_ACCESS_TOKEN"
	DefaultRegistryHost = "registry.digitalocean.com"
	realHost            = "https://api.digitalocean.com"
)

// The tags every item the driver lists carries, and the names of the one service and the one database it makes.
const (
	TagManaged   = "baori:managed"
	TagDriver    = "baori:driver"
	TagLocation  = "baori:location"
	serviceName  = "agent"
	databaseName = "desk"
	statusOK     = "true"
)

// The driver's own refusals.
var (
	ErrLocation  = errors.New("the DigitalOcean location is refused")
	ErrBaseImage = errors.New("the DigitalOcean driver needs a base image pinned by digest")
	ErrToken     = errors.New("the DigitalOcean access token is not set")
	ErrNotFound  = errors.New("the DigitalOcean environment is not attached")
	ErrScaling   = fmt.Errorf("%w: the scaling is refused", drivers.ErrNotSupported)
)

// Config is what the driver runs on.
type Config struct {
	// Env is where the endpoint seam and the customer's token are read from.
	Env func(string) string
	// Credentials names where the token is read: env, or env:<PREFIX> for <PREFIX>DIGITALOCEAN_ACCESS_TOKEN.
	Credentials drivers.Credentials
	// Key is the customer's image signing key; nil refuses every deploy.
	Key cryptojob.PublicKey
	// BaseImage is the image the app holds from attach until its first signed deploy, named
	// registry.digitalocean.com/<registry>/<repository>@sha256:<digest>. It must be pinned by digest.
	BaseImage string
	// RegistryHost is the registry host images are named under; empty is DefaultRegistryHost.
	RegistryHost string
	// Port is the port the runtime listens on inside the app; zero is 8080.
	Port int
	// Size is the App Platform instance size; empty is the smallest, apps-s-1vcpu-0.5gb.
	Size string
	// Pinned gives the image digests runs of the environment still pin; nil pins nothing.
	Pinned func(ctx context.Context, environment drivers.EnvironmentRef) ([]string, error)
	// MemoryKey makes the memory key a first attach stores as an encrypted variable; nil makes 32 random bytes.
	MemoryKey func() (string, error)
	// Scheduler arms wakes; nil is wakes.Inside, since the always-on guard keeps the time itself.
	Scheduler wakes.Scheduler
	// Poll is how long a deployment is waited on; the zero value is the client's default.
	Poll rest.Poll
	// Log, HTTP, Clock and Retry are the logger, the transport, the time and the backoff.
	Log   *slog.Logger
	HTTP  *http.Client
	Clock scheduler.Clock
	Retry rest.Retry
}

// Driver is the DigitalOcean driver.
type Driver struct {
	cfg    Config
	tokens *rest.Tokens
}

var _ drivers.Driver = (*Driver)(nil)

// New checks the credentials source and gives the driver. It reads no token until a call is sent.
func New(cfg Config) (*Driver, error) {
	if cfg.Env == nil {
		cfg.Env = func(string) string { return "" }
	}
	if cfg.Credentials.Source == "" {
		cfg.Credentials.Source = "env"
	}
	key, err := tokenKey(cfg.Credentials.Source)
	if err != nil {
		return nil, err
	}
	if cfg.MemoryKey == nil {
		cfg.MemoryKey = randomKey
	}
	if cfg.Scheduler == nil {
		cfg.Scheduler = wakes.Inside{}
	}
	if cfg.Pinned == nil {
		cfg.Pinned = func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, nil }
	}
	if cfg.RegistryHost == "" {
		cfg.RegistryHost = DefaultRegistryHost
	}
	d := &Driver{cfg: cfg}
	d.tokens = &rest.Tokens{Clock: cfg.Clock, Fetch: func(context.Context) (rest.Token, error) {
		value := strings.TrimSpace(cfg.Env(key))
		if value == "" {
			return rest.Token{}, fmt.Errorf("%w: set %s", ErrToken, key)
		}
		return rest.Token{Value: value}, nil
	}}
	return d, nil
}

func randomKey() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("making the memory key: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func (d *Driver) api() *rest.Client {
	base := d.cfg.Env(EndpointKey)
	if base == "" {
		base = realHost
	}
	return &rest.Client{
		Provider: Provider, Base: base, EndpointKey: EndpointKey, Tokens: d.tokens, HTTP: d.cfg.HTTP,
		Clock: d.cfg.Clock, Retry: d.cfg.Retry, Logger: d.cfg.Log,
	}
}

func (d *Driver) now() time.Time {
	if d.cfg.Clock == nil {
		return time.Now()
	}
	return d.cfg.Clock.Now()
}
