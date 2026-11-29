package digitalocean

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const (
	registryPath    = "/v2/registry"
	maxLoginExpiry  = 24 * time.Hour
	defaultLoginFor = time.Hour
)

// Login is what a push to the container registry needs. The password is a rest.Token, so it prints and logs as
// redacted. It is held in memory only and is never written to a Docker config file.
type Login struct {
	Host       string
	Registry   string
	Username   string
	Password   rest.Token
	Repository string
}

func (d *Driver) ensureRegistry(ctx context.Context, account string) (string, error) {
	var read struct {
		Registry struct {
			Name string `json:"name"`
		} `json:"registry"`
	}
	err := d.get(ctx, registryPath, &read)
	if err == nil {
		return read.Registry.Name, nil
	}
	if !missing(err) {
		return "", err
	}
	name := "baori-" + slug(account, partLimit*2) + "-" + hashOf(account)
	err = d.send(ctx, http.MethodPost, registryPath, map[string]string{
		"name": name, "subscription_tier_slug": "basic",
	}, &read)
	return read.Registry.Name, err
}

// RegistryLogin gives push credentials for the account's registry, good for expiry (an hour when zero, a day at
// most). It asks for the read and write credentials of the named registry, and only when DigitalOcean does not know
// that address does it ask the deprecated single registry address. Nothing is stored.
func (d *Driver) RegistryLogin(ctx context.Context, expiry time.Duration) (Login, error) {
	if expiry <= 0 {
		expiry = defaultLoginFor
	}
	expiry = min(expiry, maxLoginExpiry)
	var read struct {
		Registry struct {
			Name string `json:"name"`
		} `json:"registry"`
	}
	if err := d.get(ctx, registryPath, &read); err != nil {
		return Login{}, err
	}
	name := read.Registry.Name
	query := url.Values{"read_write": {"true"}, "expiry_seconds": {strconv.Itoa(int(expiry.Seconds()))}}
	var config struct {
		Auths map[string]struct {
			Auth string `json:"auth"`
		} `json:"auths"`
	}
	_, err := d.api().Call(ctx, rest.Request{
		Method: http.MethodGet, Path: "/v2/registries/" + url.PathEscape(name) + "/docker-credentials", Query: query,
	}, &config)
	if missing(err) {
		_, err = d.api().Call(ctx, rest.Request{
			Method: http.MethodGet, Path: registryPath + "/docker-credentials", Query: query,
		}, &config)
	}
	if err != nil {
		return Login{}, err
	}
	return d.loginFrom(name, config.Auths, d.now().Add(expiry))
}

func (d *Driver) loginFrom(name string, auths map[string]struct {
	Auth string `json:"auth"`
}, expires time.Time,
) (Login, error) {
	for _, one := range auths {
		raw, err := base64.StdEncoding.DecodeString(one.Auth)
		user, secret, found := strings.Cut(string(raw), ":")
		if err != nil || !found || user == "" || secret == "" {
			continue
		}
		return Login{
			Host: d.cfg.RegistryHost, Registry: name, Username: user, Password: rest.Token{Value: secret, Expires: expires},
			Repository: d.cfg.RegistryHost + "/" + name,
		}, nil
	}
	return Login{}, fmt.Errorf("%w: DigitalOcean gave no usable registry login", ErrLocation)
}
