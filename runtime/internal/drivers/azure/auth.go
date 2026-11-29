package azure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// The four values the customer's service principal is read by. With the source env:<PREFIX> each is read under that
// prefix, so env:ACME_ reads ACME_AZURE_TENANT_ID. The client secret is held in memory only: never in a state file,
// a release file or an output.
//
//nolint:gosec // these name environment keys, they are not credentials
const (
	KeyTenant       = "AZURE_TENANT_ID"
	KeyClient       = "AZURE_CLIENT_ID"
	KeySecret       = "AZURE_CLIENT_SECRET"
	KeySubscription = "AZURE_SUBSCRIPTION_ID"
)

const (
	armScope     = "https://management.azure.com/.default"
	loginBase    = "https://login.microsoftonline.com"
	secretLength = 32
)

// ErrSource refuses a credentials source that is neither env nor env:<PREFIX>.
var ErrSource = errors.New("the Azure credentials source is refused")

// ErrCredentials refuses a sign in with no tenant, client id or client secret set; it names each key missing.
var ErrCredentials = errors.New("the Azure credentials are not set")

func source(name string, env func(string) string) (func(string) string, error) {
	if name == sourceEnv {
		return env, nil
	}
	prefix, found := strings.CutPrefix(name, "env:")
	if !found || prefix == "" {
		return nil, fmt.Errorf("%w: %q is not env or env:<PREFIX>", ErrSource, name)
	}
	return func(key string) string { return env(prefix + key) }, nil
}

func withCredentials(cfg Config, read func(string) string) *Driver {
	d := &Driver{cfg: cfg, read: read}
	d.tokens = &rest.Tokens{Fetch: d.signIn, Clock: cfg.Clock}
	return d
}

func randomSecret() (string, error) {
	raw := make([]byte, secretLength)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("making a random secret: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func (d *Driver) login() *rest.Client {
	base := d.cfg.Env(KeyLoginEndpoint)
	if base == "" {
		base = loginBase
	}
	return d.client(base, KeyLoginEndpoint, nil)
}

func (d *Driver) signIn(ctx context.Context) (rest.Token, error) {
	missing := []string{}
	for _, key := range []string{KeyTenant, KeyClient, KeySecret} {
		if d.read(key) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return rest.Token{}, fmt.Errorf("%w: set %s", ErrCredentials, strings.Join(missing, ", "))
	}
	form := url.Values{
		keyGrantType: {"client_credentials"}, "client_id": {d.read(KeyClient)}, "client_secret": {d.read(KeySecret)},
		"scope": {armScope},
	}
	return d.login().Exchange(ctx, "/"+url.PathEscape(d.read(KeyTenant))+"/oauth2/v2.0/token", form)
}

// Subscription is the subscription id the credentials name, empty when it is not set.
func (d *Driver) Subscription() string { return d.read(KeySubscription) }
