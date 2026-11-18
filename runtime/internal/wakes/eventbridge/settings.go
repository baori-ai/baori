// Package eventbridge is the wake scheduler driver over Amazon EventBridge Scheduler: it arms each wake as a schedule
// through the REST JSON API, signed with Signature Version 4 by the standard library alone. A one-time wake is an at()
// schedule that deletes itself; a repeating wake is a cron() schedule in the route's zone.
package eventbridge

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The environment keys the driver reads its credentials from at each call, so a rotated session token is picked up.
const (
	KeyAccess = "AWS_ACCESS_KEY_ID"
	KeySecret = "AWS_SECRET_ACCESS_KEY" //nolint:gosec // the name of an environment key, not a credential
	KeyToken  = "AWS_SESSION_TOKEN"     //nolint:gosec // the name of an environment key, not a credential
)

// Service is the Signature Version 4 signing name of EventBridge Scheduler.
const Service = "scheduler"

const requestTimeout = 10 * time.Second

// ErrSettings marks settings the driver will not run on.
var ErrSettings = errors.New("the EventBridge wake settings are refused")

// Settings is what the driver runs on: the region, the endpoint (empty is the region's own), the schedule group, the
// target that runs guard wake and the role the scheduler assumes to invoke it, and the reader of the credentials.
type Settings struct {
	Region    string
	Endpoint  string
	Group     string
	TargetARN string
	RoleARN   string
	Env       func(string) string
	// Client sends the requests. Nil is a client with a ten second timeout.
	Client *http.Client
	// Clock reads the time a request is signed at and waits between attempts. Nil is the system clock.
	Clock scheduler.Clock
}

// EndpointOf is the endpoint the settings reach: the one given, or https://scheduler.<region>.amazonaws.com.
func (s Settings) EndpointOf() string {
	if s.Endpoint != "" {
		return s.Endpoint
	}
	return "https://" + Service + "." + s.Region + ".amazonaws.com"
}

// base checks the endpoint: https, or plain http on a loopback host only.
func (s Settings) base() (*url.URL, error) {
	endpoint := s.EndpointOf()
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, fmt.Errorf("%w: the endpoint %q is not an http or https address", ErrSettings, endpoint)
	}
	if parsed.Scheme == "http" && !loopback(parsed.Hostname()) {
		return nil, fmt.Errorf("%w: the endpoint %s is plain http on a host that is not this machine; use https, "+
			"or http on localhost, 127.0.0.1 or ::1 for an emulator", ErrSettings, endpoint)
	}
	return parsed, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(host)
	return err == nil && address.Unmap().IsLoopback()
}

// Client is the driver: a wakes.Scheduler over EventBridge Scheduler.
type Client struct {
	settings Settings
	base     *url.URL
}

// New checks the settings and gives the driver over them.
func New(settings Settings) (*Client, error) {
	base, err := settings.base()
	if err != nil {
		return nil, err
	}
	if settings.Client == nil {
		settings.Client = &http.Client{Timeout: requestTimeout}
	}
	if settings.Clock == nil {
		settings.Clock = scheduler.SystemClock{}
	}
	if settings.Env == nil {
		settings.Env = func(string) string { return "" }
	}
	return &Client{settings: settings, base: base}, nil
}
