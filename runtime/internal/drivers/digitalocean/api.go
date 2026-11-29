package digitalocean

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const pageSize = "200"

const fieldName = "name"

// each reads every page of a listing at path and hands each item under key to take. DigitalOcean names the next page
// in links.pages.next.
func (d *Driver) each(ctx context.Context, path, key string, take func(json.RawMessage) error) error {
	first := rest.Request{Method: http.MethodGet, Path: path, Query: url.Values{"per_page": {pageSize}}}
	return d.api().Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		next, err := pageOf(answer, key, take)
		if err != nil || next == "" {
			return nil, err
		}
		return &rest.Request{Method: http.MethodGet, Path: next}, nil
	})
}

func pageOf(answer rest.Answer, key string, take func(json.RawMessage) error) (string, error) {
	var page struct {
		Links struct {
			Pages struct {
				Next string `json:"next"`
			} `json:"pages"`
		} `json:"links"`
	}
	if err := answer.Decode(&page); err != nil {
		return "", err
	}
	var body map[string]json.RawMessage
	if err := answer.Decode(&body); err != nil {
		return "", err
	}
	var items []json.RawMessage
	if raw := body[key]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return "", err
		}
	}
	for _, item := range items {
		if err := take(item); err != nil {
			return "", err
		}
	}
	return page.Links.Pages.Next, nil
}

func (d *Driver) get(ctx context.Context, path string, out any) error {
	_, err := d.api().Call(ctx, rest.Request{Method: http.MethodGet, Path: path}, out)
	return err
}

func (d *Driver) send(ctx context.Context, method, path string, body, out any) error {
	_, err := d.api().Call(ctx, rest.Request{Method: method, Path: path, JSON: body}, out)
	return err
}

func (d *Driver) getWith(ctx context.Context, path string, query url.Values, out any) error {
	_, err := d.api().Call(ctx, rest.Request{Method: http.MethodGet, Path: path, Query: query}, out)
	return err
}

// tokenKey is the environment key the token is read from: the standard name, or the name under the prefix of an
// env:<PREFIX> source.
func tokenKey(source string) (string, error) {
	if source == "env" {
		return TokenKey, nil
	}
	prefix, found := strings.CutPrefix(source, "env:")
	if !found || prefix == "" {
		return "", fmt.Errorf("%w: %q is not env or env:<PREFIX>", ErrToken, source)
	}
	return prefix + TokenKey, nil
}

// probe is one cheap read that needs one scope.
type probe struct {
	scope string
	path  string
	query url.Values
}

// probes are the reads VerifyAccess makes after the account read. DigitalOcean has no call that lists a token's
// scopes, so a refusal of a read names the scope that read needs. A 404 means the scope is held and the thing
// is not there yet.
func probes() []probe {
	one := url.Values{"per_page": {"1"}}
	return []probe{
		{"app:read", "/v2/apps", one},
		{"project:read", "/v2/projects", one},
		{"database:read", "/v2/databases", nil},
		{"registry:read", "/v2/registry", nil},
		{"monitoring:read", "/v2/monitoring/metrics/apps/cpu_percentage", url.Values{"app_id": {"baori-probe"}}},
	}
}

// VerifyAccess reads the account, then one cheap read for each scope the driver needs, and names every scope a 403
// answer shows missing. A scope for a write cannot be tried without making a change, so the writes the driver makes
// are named in docs/drivers/digitalocean.md and checked by the first attach. It never gives the token back.
func (d *Driver) VerifyAccess(ctx context.Context, _ drivers.Credentials) (drivers.Access, error) {
	api := d.api()
	missing := []string{}
	_, err := api.Do(ctx, rest.Request{Method: http.MethodGet, Path: "/v2/account"})
	switch {
	case rest.IsStatus(err, http.StatusForbidden):
		missing = append(missing, "account:read")
	case rest.IsStatus(err, http.StatusUnauthorized):
		return drivers.Access{}, fmt.Errorf("%w: DigitalOcean refused it; make a new one with baori's scopes", ErrToken)
	case err != nil:
		return drivers.Access{}, err
	}
	for _, one := range probes() {
		_, err := api.Do(ctx, rest.Request{Method: http.MethodGet, Path: one.path, Query: one.query})
		switch {
		case rest.IsStatus(err, http.StatusForbidden):
			missing = append(missing, one.scope)
		case err != nil && !rest.IsStatus(err, http.StatusNotFound, http.StatusBadRequest, http.StatusUnprocessableEntity):
			return drivers.Access{}, err
		}
	}
	return drivers.Access{Missing: missing, Extra: []string{}}, nil
}
