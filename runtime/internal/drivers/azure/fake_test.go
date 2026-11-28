package azure_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fake bearer and registry tokens, obviously fake values, and the fixed time revisions are created from.
//
//nolint:gosec // fake values for a fake server
const (
	fakeToken    = "fake-arm-token"
	fakeRefresh  = "fake-registry-refresh"
	fakeAccess   = "fake-registry-access"
	identityPrin = "00000000-0000-0000-0000-0000000000aa"
)

// call is one request the fake saw: what it was, and whether it carried a secret in its body.
type call struct {
	method, path, query, body, authorization, ifMatch string
}

// fakeARM is an httptest fake of the documented Azure Resource Manager shapes the driver calls. Each handler cites
// the Microsoft Learn page it follows, read on 28 November 2026:
//   - Container Apps create, update (JSON merge patch), list revisions, activate and deactivate revision, and jobs
//     create, update and start: https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/ (api-version
//     2026-07-01). Create and update answer with Azure-AsyncOperation. The If-Match entity tag on an app is the ARM
//     convention; the page lists no etag field, so a live account must confirm it (docs/drivers/azure.md).
//   - Permissions list: https://learn.microsoft.com/en-us/rest/api/authorization/permissions/list-for-resource-group
//     (api-version 2022-04-01): value[] of actions, notActions, dataActions, notDataActions, nextLink.
//   - Resources list by resource group, which leaves the tags out when it is filtered by tag:
//     https://learn.microsoft.com/en-us/rest/api/resources/resources/list-by-resource-group
//   - PostgreSQL Flexible Server stop and start: https://learn.microsoft.com/en-us/rest/api/postgresql/servers/stop
//     (api-version 2026-10-01).
//   - Registry token exchange: https://github.com/Azure/acr/blob/main/docs/AAD-OAuth.md
type fakeARM struct {
	t       *testing.T
	server  *httptest.Server
	mu      sync.Mutex
	stored  map[string]map[string]any
	etags   map[string]int
	calls   []call
	revs    map[string][]*fakeRevision
	staleOn string
	perms   string
	permsP2 string
	deleted []string
	orig    map[string]string
	running bool
	slow    int
	failOn  string
	failBy  string
	garbage string
	noToken bool
}

type fakeRevision struct {
	name, image string
	active      bool
	created     time.Time
}

func apiError(code string) map[string]any {
	return map[string]any{"error": map[string]any{keyCode: code}}
}

func newFakeARM(t *testing.T) *fakeARM {
	t.Helper()
	f := &fakeARM{
		t: t, stored: map[string]map[string]any{}, etags: map[string]int{}, orig: map[string]string{},
		revs: map[string][]*fakeRevision{},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeARM) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{
		r.Method, r.URL.Path, r.URL.RawQuery, string(raw), r.Header.Get("Authorization"), r.Header.Get("If-Match"),
	})
	path := strings.ToLower(r.URL.Path)
	switch {
	case f.injected(w, r, path):
	case strings.HasPrefix(path, "/oauth2/"), strings.HasSuffix(path, "/oauth2/v2.0/token"):
		f.token(w, path, raw)
	case strings.HasPrefix(path, "/operations/"):
		f.poll(w)
	case r.Header.Get("Authorization") != "Bearer "+fakeToken:
		write(w, 401, apiError("InvalidAuthenticationToken"))
	default:
		f.arm(w, r, path, raw)
	}
}

func (f *fakeARM) injected(w http.ResponseWriter, r *http.Request, path string) bool {
	switch {
	case f.failOn != "" && strings.Contains(path, f.failOn) && (f.failBy == "" || f.failBy == r.Method):
		write(w, 403, apiError("AuthorizationFailed"))
	case f.garbage != "" && strings.Contains(path, f.garbage) && r.Method == http.MethodGet:
		_, _ = io.WriteString(w, "not json")
	default:
		return false
	}
	return true
}

func (f *fakeARM) poll(w http.ResponseWriter) {
	if f.slow > 0 {
		f.slow--
		w.Header().Set("Retry-After", "3")
		write(w, 200, map[string]any{"status": "InProgress"})
		return
	}
	write(w, 200, map[string]any{"status": "Succeeded"})
}

func (f *fakeARM) token(w http.ResponseWriter, path string, raw []byte) {
	form, _ := url.ParseQuery(string(raw))
	switch {
	case f.noToken && strings.HasPrefix(path, "/oauth2/"):
		write(w, 200, map[string]any{})
	case strings.HasSuffix(path, "/oauth2/exchange"):
		write(w, 200, map[string]any{"refresh_token": fakeRefresh})
	case strings.HasSuffix(path, "/oauth2/token") && form.Get("grant_type") == "refresh_token":
		write(w, 200, map[string]any{"access_token": fakeAccess})
	case form.Get("client_secret") != clientSecret || form.Get("grant_type") != "client_credentials":
		write(w, 401, map[string]any{"error": "invalid_client"})
	default:
		write(w, 200, map[string]any{"access_token": fakeToken, "expires_in": 3600, "token_type": "Bearer"})
	}
}

func (f *fakeARM) operation(w http.ResponseWriter) {
	w.Header().Set("Azure-AsyncOperation", f.server.URL+"/operations/op1?api-version=2022-04-01")
}

func (f *fakeARM) arm(w http.ResponseWriter, r *http.Request, path string, raw []byte) {
	switch r.Method {
	case http.MethodGet:
		f.read(w, r, path)
	case http.MethodPost:
		f.act(w, path)
	case http.MethodDelete:
		f.remove(w, r, path)
	default:
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.orig[path] = r.URL.Path
		f.write(w, r.Method, path, body, r.Header.Get("If-Match"))
	}
}

func (f *fakeARM) read(w http.ResponseWriter, r *http.Request, path string) {
	switch {
	case strings.HasSuffix(path, "/providers/microsoft.authorization/permissions"):
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "2" {
			_, _ = io.WriteString(w, f.permsP2)
			return
		}
		_, _ = io.WriteString(w, f.perms)
	case strings.HasSuffix(path, "/resources"):
		f.list(w, r)
	case strings.HasSuffix(path, "/revisions"):
		f.revisions(w, r, strings.TrimSuffix(path, "/revisions"))
	default:
		f.get(w, path)
	}
}

func (f *fakeARM) act(w http.ResponseWriter, path string) {
	switch {
	case strings.Contains(path, "/revisions/"):
		f.flip(w, path)
	case f.running && strings.HasSuffix(path, "/start"):
		write(w, 409, apiError("ServerIsNotStopped"))
	default:
		f.operation(w)
		write(w, 202, map[string]any{})
	}
}

func (f *fakeARM) remove(w http.ResponseWriter, r *http.Request, path string) {
	if f.stored[path] == nil {
		write(w, 404, apiError(notFound))
		return
	}
	f.deleted = append(f.deleted, r.URL.Path)
	delete(f.stored, path)
	f.operation(w)
	write(w, 200, map[string]any{})
}

func (f *fakeARM) list(w http.ResponseWriter, r *http.Request) {
	items := []map[string]any{}
	for _, path := range slices.Sorted(maps.Keys(f.stored)) {
		body := f.stored[path]
		if tags, ok := body["tags"].(map[string]any); ok && tags != nil {
			items = append(items, map[string]any{"id": f.orig[path], "type": typeOf(f.orig[path]), "tags": tags})
		}
	}
	items = append(items, map[string]any{"id": "/x/untagged", "type": "Microsoft.Network/other", "tags": map[string]any{}})
	if r.URL.Query().Get("page") == "" {
		next := f.server.URL + r.URL.Path + "?api-version=2021-04-01&page=2"
		write(w, 200, map[string]any{keyValue: items[:1], "nextLink": next})
		return
	}
	write(w, 200, map[string]any{keyValue: items[1:]})
}

func typeOf(path string) string {
	parts := strings.Split(path, "/providers/")
	if len(parts) < 2 {
		return "Microsoft.Resources/resourceGroups"
	}
	segments := strings.Split(parts[len(parts)-1], "/")
	return segments[0] + "/" + segments[1]
}

func (f *fakeARM) get(w http.ResponseWriter, path string) {
	body, found := f.stored[path]
	if !found {
		write(w, 404, apiError(notFound))
		return
	}
	out := map[string]any{"name": path[strings.LastIndex(path, "/")+1:], "id": path}
	for key, value := range body {
		out[key] = value
	}
	if strings.Contains(path, "/userassignedidentities/") {
		out["properties"] = map[string]any{"principalId": identityPrin}
	}
	if revisions := f.revs[path]; len(revisions) > 0 {
		props, _ := out["properties"].(map[string]any)
		props = copyMap(props)
		props["latestReadyRevisionName"] = revisions[len(revisions)-1].name
		out["properties"] = props
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, f.etags[path]))
	}
	write(w, 200, out)
}

func (f *fakeARM) revisions(w http.ResponseWriter, r *http.Request, app string) {
	value := []map[string]any{}
	all := f.revs[app]
	second := r.URL.Query().Get("page") == "2"
	for at, one := range all {
		if second != (at > 0) {
			continue
		}
		value = append(value, map[string]any{"name": one.name, "properties": map[string]any{
			"active": one.active, "createdTime": one.created.Format(time.RFC3339), "replicas": 1,
			"template": map[string]any{"containers": []any{map[string]any{"image": one.image}}},
		}})
	}
	if !second && len(all) > 1 {
		next := f.server.URL + r.URL.Path + "?api-version=2026-07-01&page=2"
		write(w, 200, map[string]any{keyValue: value, "nextLink": next})
		return
	}
	write(w, 200, map[string]any{keyValue: value})
}

func (f *fakeARM) flip(w http.ResponseWriter, path string) {
	app, rest, _ := strings.Cut(path, "/revisions/")
	name, action, _ := strings.Cut(rest, "/")
	for _, one := range f.revs[app] {
		if strings.EqualFold(one.name, name) {
			one.active = action == "activate"
		}
	}
	f.operation(w)
	write(w, 200, map[string]any{})
}

func copyMap(in map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range in {
		out[key] = value
	}
	return out
}
