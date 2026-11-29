package gcp

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// KeyEnv is the environment key, under the customer's prefix, that holds the whole service-account key JSON file.
const KeyEnv = "GOOGLE_SERVICE_ACCOUNT_KEY"

const (
	scopeCloud = "https://www.googleapis.com/auth/cloud-platform"
	audience   = "https://oauth2.googleapis.com/token"
	grantType  = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	tokenPath  = "/token"
	assertFor  = time.Hour
	sourceEnv  = "env"
)

// ErrKey refuses a service-account key the driver cannot use. It never holds any part of the key.
var ErrKey = errors.New("the Google Cloud service-account key is not usable")

// ErrSource refuses a credentials source that is neither env nor env:<PREFIX>.
var ErrSource = errors.New("the credentials source is refused")

// Permissions is the exact list VerifyAccess asks the project about; it names what the driver calls.
func Permissions() []string {
	return []string{
		"resourcemanager.projects.get",
		"run.operations.get", "run.services.create", "run.services.get", "run.services.update", "run.services.list",
		"run.revisions.get", "run.revisions.list",
		"run.jobs.create", "run.jobs.get", "run.jobs.update", "run.jobs.list", "run.jobs.run", "run.jobs.runWithOverrides",
		"iam.serviceaccounts.actAs",
		"cloudsql.instances.create", "cloudsql.instances.get", "cloudsql.instances.list", "cloudsql.instances.update",
		"cloudsql.users.create",
		"artifactregistry.repositories.create", "artifactregistry.repositories.get", "artifactregistry.repositories.list",
		"artifactregistry.repositories.uploadArtifacts", "artifactregistry.repositories.downloadArtifacts",
		"cloudscheduler.jobs.create", "cloudscheduler.jobs.get", "cloudscheduler.jobs.update",
		"cloudscheduler.jobs.list", "cloudscheduler.jobs.pause", "cloudscheduler.jobs.enable",
		"monitoring.timeSeries.list",
	}
}

type account struct {
	email   string
	keyID   string
	project string
	key     *rsa.PrivateKey
}

type keyFile struct {
	Type       string `json:"type"`
	Project    string `json:"project_id"`
	KeyID      string `json:"private_key_id"`
	PrivateKey string `json:"private_key"`
	Email      string `json:"client_email"`
}

func reader(source string, env func(string) string) (func(string) string, error) {
	if source == sourceEnv {
		return env, nil
	}
	prefix, found := strings.CutPrefix(source, "env:")
	if !found || prefix == "" {
		return nil, fmt.Errorf("%w: %q is not env or env:<PREFIX>", ErrSource, source)
	}
	return func(key string) string { return env(prefix + key) }, nil
}

func fixKey(what string) error {
	return fmt.Errorf("%w: %s; set %s, under the credentials prefix, to the whole key JSON file", ErrKey, what, KeyEnv)
}

func readAccount(read func(string) string) (account, error) {
	text := read(KeyEnv)
	if strings.TrimSpace(text) == "" {
		return account{}, fixKey("none is set")
	}
	var file keyFile
	if json.Unmarshal([]byte(text), &file) != nil || file.Email == "" {
		return account{}, fixKey("it is not a service-account key file")
	}
	block, _ := pem.Decode([]byte(file.PrivateKey))
	if block == nil {
		return account{}, fixKey("its private key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, isRSA := parsed.(*rsa.PrivateKey)
	if err != nil || !isRSA {
		return account{}, fixKey("its private key is not an RSA PKCS8 key")
	}
	return account{email: file.Email, keyID: file.KeyID, project: file.Project, key: key}, nil
}

type claims struct {
	Issuer   string `json:"iss"`
	Scope    string `json:"scope"`
	Audience string `json:"aud"`
	Issued   int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

func (d *Driver) fetch(ctx context.Context) (rest.Token, error) {
	who, err := readAccount(d.read)
	if err != nil {
		return rest.Token{}, err
	}
	now := d.now()
	assertion, err := signing.SignJWT(who.key, who.keyID, claims{
		Issuer: who.email, Scope: scopeCloud, Audience: audience, Issued: now.Unix(), Expires: now.Add(assertFor).Unix(),
	})
	if err != nil {
		return rest.Token{}, fixKey("it could not sign")
	}
	form := url.Values{"grant_type": {grantType}, "assertion": {assertion}}
	return d.plain(hostToken).Exchange(ctx, tokenPath, form)
}

func (d *Driver) project() (string, error) {
	if d.cfg.Project != "" {
		return d.cfg.Project, nil
	}
	who, err := readAccount(d.read)
	if err != nil || who.project == "" {
		return "", errors.Join(err, errors.New("set the project the access check runs in"))
	}
	return who.project, nil
}

func (d *Driver) runAs() (string, error) {
	if d.cfg.RunAs != "" {
		return d.cfg.RunAs, nil
	}
	who, err := readAccount(d.read)
	return who.email, err
}

// VerifyAccess asks the project which of Permissions the key's account holds, and names each one it does not.
func (d *Driver) VerifyAccess(ctx context.Context, _ drivers.Credentials) (drivers.Access, error) {
	project, err := d.project()
	if err != nil {
		return drivers.Access{}, err
	}
	asked := Permissions()
	var granted struct {
		Permissions []string `json:"permissions"`
	}
	request := rest.Request{
		Method: http.MethodPost, Path: "/v3/projects/" + project + ":testIamPermissions",
		JSON: map[string][]string{"permissions": asked},
	}
	if _, err := d.client(hostResource).Call(ctx, request, &granted); err != nil {
		return drivers.Access{}, err
	}
	missing := []string{}
	for _, permission := range asked {
		if !slices.Contains(granted.Permissions, permission) {
			missing = append(missing, permission)
		}
	}
	return drivers.Access{Missing: missing}, nil
}
