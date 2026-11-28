package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
)

// The fake's own names and values; the tokens are made-up strings the fake checks, not credentials.
//
//nolint:gosec // fake values for the httptest fake
const (
	azureRegion  = "westeurope"
	azureToken   = "fake-entra-token"
	azureRefresh = "fake-acr-refresh"
	keyProps     = "properties"
	keyTemplate  = "template"
)

// azureRepo is the agent repository in the registry the Azure driver names for the test subscription and region.
func azureRepo() string {
	sum := sha256.Sum256([]byte(azureSub + "\x00" + azureRegion))
	return "baori" + hex.EncodeToString(sum[:])[:12] + ".azurecr.io/agent"
}

// azureRevision is one Container Apps revision: its name, template and whether it is active.
type azureRevision struct {
	name     string
	template map[string]any
	active   bool
}

// azureFake is an httptest stand-in, behind the driver's three endpoint seams, for Microsoft Entra's token endpoint,
// the registry's token exchange and Azure Resource Manager: permissions, and every resource kept by its path as
// written, PATCH merged into it. A container app gets a revision whenever its image changes, and its traffic follows
// the ingress the patch gives. Writes answer at once, with no long-running operation. The shapes follow the
// Container Apps REST reference at https://learn.microsoft.com/rest/api/containerapps/ (read 28 November 2026);
// nothing reaches Azure.
type azureFake struct {
	mu        sync.Mutex
	srv       *httptest.Server
	docs      map[string]map[string]any
	revisions map[string][]*azureRevision
	writeLog
}

func newAzureFake(t *testing.T, b *bench) *azureFake {
	t.Helper()
	f := &azureFake{docs: map[string]map[string]any{}, revisions: map[string][]*azureRevision{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	for _, key := range []string{azure.KeyEndpoint, azure.KeyLoginEndpoint, azure.KeyRegistryEndpoint} {
		b.env[key] = f.srv.URL
	}
	b.env[prefix+azure.KeyTenant], b.env[prefix+azure.KeyClient] = "fake-tenant", "fake-client"
	b.env[prefix+azure.KeySecret], b.env[prefix+azure.KeySubscription] = "fake-client-secret", azureSub
	b.env[azure.KeyBaseImage] = azureRepo()
	return f
}

func (f *azureFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.ToLower(r.URL.Path)
	switch {
	case strings.HasSuffix(path, "/oauth2/v2.0/token"):
		answer(w, http.StatusOK, map[string]any{"access_token": azureToken, "expires_in": 3600, "token_type": "Bearer"})
	case path == "/oauth2/exchange":
		answer(w, http.StatusOK, map[string]any{"refresh_token": azureRefresh})
	case r.Header.Get("Authorization") != "Bearer "+azureToken:
		answer(w, http.StatusUnauthorized, map[string]any{jsonError: map[string]any{jsonCode: "InvalidAuthenticationToken"}})
	case strings.HasSuffix(path, "/providers/microsoft.authorization/permissions"):
		all := []any{"*"}
		answer(w, http.StatusOK, map[string]any{"value": []any{map[string]any{
			"actions": all, "notActions": []any{}, "dataActions": all, "notDataActions": []any{},
		}}})
	case r.Method == http.MethodGet:
		f.get(w, path)
	default:
		f.add(r.Method + " " + path)
		f.write(w, r, path)
	}
}

func (f *azureFake) get(w http.ResponseWriter, path string) {
	if app, found := strings.CutSuffix(path, "/revisions"); found {
		list := []any{}
		for i, one := range f.revisions[app] {
			list = append(list, map[string]any{jsonName: one.name, keyProps: map[string]any{
				"active": one.active, "createdTime": fmt.Sprintf("2026-11-28T10:00:%02dZ", i), keyTemplate: one.template,
			}})
		}
		answer(w, http.StatusOK, map[string]any{"value": list})
		return
	}
	held, found := f.docs[path]
	if !found {
		answer(w, http.StatusNotFound, map[string]any{jsonError: map[string]any{jsonCode: "ResourceNotFound"}})
		return
	}
	w.Header().Set("ETag", `"1"`)
	answer(w, http.StatusOK, held)
}

func (f *azureFake) write(w http.ResponseWriter, r *http.Request, path string) {
	if app, action, found := strings.Cut(path, "/revisions/"); found {
		for _, one := range f.revisions[app] {
			if strings.HasPrefix(action, one.name+"/") {
				one.active = strings.HasSuffix(action, "/activate")
			}
		}
		answer(w, http.StatusOK, map[string]any{})
		return
	}
	body := read(r)
	if r.Method == http.MethodPut || f.docs[path] == nil {
		f.docs[path] = map[string]any{}
	}
	merge(f.docs[path], body)
	if strings.Contains(path, "/userassignedidentities/") {
		merge(f.docs[path], map[string]any{keyProps: map[string]any{"principalId": "00000000-0000-4000-8000-0000000000aa"}})
	}
	if strings.Contains(path, "/containerapps/") {
		f.revise(path)
	}
	answer(w, http.StatusOK, f.docs[path])
}

// merge writes src into dst the way a JSON merge patch does: objects merge key by key, anything else is replaced.
func merge(dst, src map[string]any) {
	for key, value := range src {
		into, isMap := dst[key].(map[string]any)
		from, fromMap := value.(map[string]any)
		if isMap && fromMap {
			merge(into, from)
			continue
		}
		dst[key] = value
	}
}

// revise gives the app a new revision when its image changes and sets the newest one as latest ready.
func (f *azureFake) revise(path string) {
	properties, _ := f.docs[path][keyProps].(map[string]any)
	template, _ := properties[keyTemplate].(map[string]any)
	held := f.revisions[path]
	if len(held) == 0 || azureImage(held[len(held)-1].template) != azureImage(template) {
		held = append(held, &azureRevision{
			name: fmt.Sprintf("app--%06d", len(held)+1), template: maps.Clone(template), active: true,
		})
		f.revisions[path] = held
	}
	properties["latestReadyRevisionName"] = held[len(held)-1].name
}

// running is the image the one app's traffic goes to, and how many apps the fake holds.
func (f *azureFake) running() (string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	image, apps := "", 0
	for path, held := range f.revisions {
		apps++
		properties, _ := f.docs[path][keyProps].(map[string]any)
		serving, _ := properties["latestReadyRevisionName"].(string)
		configuration, _ := properties["configuration"].(map[string]any)
		ingress, _ := configuration["ingress"].(map[string]any)
		for _, raw := range asList(ingress["traffic"]) {
			if one, _ := raw.(map[string]any); one["revisionName"] != nil {
				serving, _ = one["revisionName"].(string)
			}
		}
		for _, one := range held {
			if one.name == serving {
				image = azureImage(one.template)
			}
		}
	}
	return image, apps
}

// azureImage is the image of a Container Apps template's first container.
func azureImage(template map[string]any) string {
	return imageIn(map[string]any{keyTemplate: template})
}

func asList(value any) []any {
	list, _ := value.([]any)
	return list
}

// releases is how many revisions Container Apps has made across the fake's apps.
func (f *azureFake) releases() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, held := range f.revisions {
		n += len(held)
	}
	return n
}
