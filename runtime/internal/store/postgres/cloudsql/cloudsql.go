// Package cloudsql is how the guard signs in to its run database on Google Cloud: Cloud SQL IAM database
// authentication over the Cloud SQL socket Cloud Run mounts at /cloudsql. The database user is the service account the
// guard runs as, and the password is a short-lived OAuth token the metadata server gives that account, fetched before
// each new connection, so no database password exists anywhere. The metadata server is reached only here, by its own
// client, never through the outbound fence whose allowed list governs runs.
package cloudsql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// The settings the Google Cloud driver gives the service and jobs: the Cloud SQL instance connection name and the IAM
// database user.
const (
	ConnectionSetting = "BAORI_GCP_SQL_CONNECTION"
	UserSetting       = "BAORI_GCP_SQL_USER"
)

// MetadataHostSetting is the setting Google's own libraries read to reach a metadata server elsewhere. The guard takes
// it only for a loopback host, as tests and local emulators give, so a token is never asked of a host outside.
const MetadataHostSetting = "GCE_METADATA_HOST"

// The metadata server, its token address for the account the guard runs as, and the header both sides carry.
const (
	metadataHost   = "metadata.google.internal"
	accountsPath   = "/computeMetadata/v1/instance/service-accounts/"
	defaultAccount = "default"
	flavorHeader   = "Metadata-Flavor"
	flavorGoogle   = "Google"
	socketDir      = "/cloudsql/"
	database       = "postgres"
	answerLimit    = 1 << 16
	requestTimeout = 5 * time.Second
	renewBefore    = time.Minute
)

// ErrToken marks a token the metadata server did not give. Its sentences never carry a token.
var ErrToken = errors.New("the Cloud SQL sign-in token could not be fetched from the metadata server")

// ErrMetadataHost refuses a metadata host override that is not on this machine.
var ErrMetadataHost = errors.New("the metadata host override is not a loopback address")

// Address is the url of the run database over the Cloud SQL socket of the instance, as the IAM database user. It holds
// no password: Tokens gives one before each connection.
func Address(connection, user string) string {
	address := url.URL{
		Scheme: "postgres", User: url.User(user), Path: "/" + database,
		RawQuery: url.Values{"host": {socketDir + connection}}.Encode(),
	}
	return address.String()
}

// Tokens fetches the account's OAuth token from the metadata server and keeps it until a minute before it expires.
type Tokens struct {
	base   string
	client *http.Client
	now    func() time.Time
	mu     sync.Mutex
	token  string
	until  time.Time
}

// NewTokens reads the metadata host from the environment: the metadata server, or a loopback override, refused
// otherwise. A nil clock is the system clock.
func NewTokens(env func(string) string, now func() time.Time) (*Tokens, error) {
	host := metadataHost
	if override := env(MetadataHostSetting); override != "" {
		if !loopback(override) {
			return nil, fmt.Errorf("%w: %s names a host outside this machine; unset it", ErrMetadataHost,
				MetadataHostSetting)
		}
		host = override
	}
	if now == nil {
		now = time.Now
	}
	direct := &http.Transport{Proxy: nil}
	return &Tokens{base: "http://" + host, client: &http.Client{Transport: direct, Timeout: requestTimeout}, now: now}, nil
}

func loopback(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	ip := net.ParseIP(name)
	return name == "localhost" || (ip != nil && ip.IsLoopback())
}

// Password gives a token to sign in with, fetching a new one when the kept one is gone or about to expire.
func (t *Tokens) Password(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" && t.now().Before(t.until) {
		return t.token, nil
	}
	token, lasts, err := t.fetch(ctx)
	if err != nil {
		return "", err
	}
	t.token, t.until = token, t.now().Add(lasts-renewBefore)
	return token, nil
}

type answer struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (t *Tokens) fetch(ctx context.Context) (string, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.base+accountsPath+defaultAccount+"/token", nil)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %w", ErrToken, err)
	}
	req.Header.Set(flavorHeader, flavorGoogle)
	resp, err := t.client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("%w: the metadata server did not answer; the guard runs on Cloud Run with its service "+
			"account, check the service's account", ErrToken)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.Header.Get(flavorHeader) != flavorGoogle {
		return "", 0, fmt.Errorf("%w: the metadata server answered %d", ErrToken, resp.StatusCode)
	}
	var got answer
	if err := json.NewDecoder(io.LimitReader(resp.Body, answerLimit)).Decode(&got); err != nil ||
		got.AccessToken == "" || got.ExpiresIn <= 0 {
		return "", 0, fmt.Errorf("%w: its answer holds no token", ErrToken)
	}
	return got.AccessToken, time.Duration(got.ExpiresIn) * time.Second, nil
}
