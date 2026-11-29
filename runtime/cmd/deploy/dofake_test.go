package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
)

// The fake's own names and values; the tokens are made-up strings the fake checks, not credentials.
//
//nolint:gosec // fake values for the httptest fake
const (
	doRegistry  = "acme-registry"
	doPushUser  = "fake-push-user"
	doPushPass  = "fake-push-password"
	doToken     = "fake-do-token"
	doRepo      = digitalocean.DefaultRegistryHost + "/" + doRegistry + "/agent"
	doAgentName = "agent"
)

// doFake is an httptest stand-in for the parts of the DigitalOcean API a deploy reaches: the account and scope reads,
// projects, the container registry and its push login, Managed PostgreSQL, and App Platform apps with their
// deployments and rollback. The shapes follow the official API reference at
// https://docs.digitalocean.com/reference/api/ (read 28 November 2026); nothing here reaches DigitalOcean.
type doFake struct {
	mu          sync.Mutex
	srv         *httptest.Server
	next        int
	projects    []any
	databases   []any
	apps        map[string]map[string]any
	deployments map[string][]map[string]any
	writeLog
}

func newDOFake(t *testing.T, b *bench) *doFake {
	t.Helper()
	f := &doFake{apps: map[string]map[string]any{}, deployments: map[string][]map[string]any{}}
	mux := http.NewServeMux()
	f.reads(mux)
	f.makes(mux)
	f.appRoutes(mux)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+doToken {
			answer(w, http.StatusUnauthorized, map[string]any{"id": "unauthorized"})
			return
		}
		if r.Method != http.MethodGet {
			f.add(r.Method + " " + r.URL.Path)
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)
	b.env[digitalocean.EndpointKey] = f.srv.URL
	b.env[prefix+digitalocean.TokenKey] = doToken
	b.env[KeyDigitalOceanBaseImage] = doRepo
	return f
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func read(r *http.Request) map[string]any {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	return body
}

func (f *doFake) id() string {
	f.next++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", f.next)
}

func (f *doFake) reads(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/account", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"account": map[string]any{jsonStatus: "active"}})
	})
	mux.HandleFunc("GET /v2/projects", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"projects": f.projects})
	})
	mux.HandleFunc("GET /v2/databases", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"databases": f.databases})
	})
	mux.HandleFunc("GET /v2/registry", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"registry": map[string]any{jsonName: doRegistry}})
	})
	mux.HandleFunc("GET /v2/registries/{name}/docker-credentials", func(w http.ResponseWriter, _ *http.Request) {
		auth := base64.StdEncoding.EncodeToString([]byte(doPushUser + ":" + doPushPass))
		answer(w, http.StatusOK, map[string]any{"auths": map[string]any{
			digitalocean.DefaultRegistryHost: map[string]any{"auth": auth},
		}})
	})
	mux.HandleFunc("GET /v2/monitoring/metrics/apps/{name}", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusNotFound, map[string]any{"id": "not_found"})
	})
	mux.HandleFunc("GET /v2/databases/{id}", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, map[string]any{"database": map[string]any{"id": r.PathValue("id"), jsonStatus: "online"}})
	})
	mux.HandleFunc("GET /v2/databases/{id}/firewall", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"rules": []any{}})
	})
}

func (f *doFake) makes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v2/projects", func(w http.ResponseWriter, r *http.Request) {
		made := read(r)
		made["id"] = f.id()
		f.projects = append(f.projects, made)
		answer(w, http.StatusCreated, map[string]any{"project": made})
	})
	mux.HandleFunc("POST /v2/databases", func(w http.ResponseWriter, r *http.Request) {
		made := read(r)
		made["id"], made[jsonStatus] = f.id(), "online"
		f.databases = append(f.databases, made)
		answer(w, http.StatusCreated, map[string]any{"database": made})
	})
	mux.HandleFunc("PUT /v2/databases/{id}/firewall", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusNoContent, nil)
	})
}

// deploy makes the spec's image the app's active deployment, as App Platform does once a deployment ends.
func (f *doFake) deploy(id string, spec map[string]any) map[string]any {
	made := map[string]any{
		"id": f.id(), "phase": "ACTIVE", "created_at": fmt.Sprintf("2026-11-28T10:%02d:00Z", f.next),
		"spec": spec,
	}
	for _, held := range f.deployments[id] {
		held["phase"] = "SUPERSEDED"
	}
	f.deployments[id] = append(f.deployments[id], made)
	f.apps[id] = map[string]any{"id": id, "spec": spec, "active_deployment": made}
	return f.apps[id]
}

func (f *doFake) appRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/apps", func(w http.ResponseWriter, _ *http.Request) {
		all := []any{}
		for _, one := range f.apps {
			all = append(all, one)
		}
		answer(w, http.StatusOK, map[string]any{"apps": all})
	})
	mux.HandleFunc("POST /v2/apps", func(w http.ResponseWriter, r *http.Request) {
		spec, _ := read(r)["spec"].(map[string]any)
		answer(w, http.StatusOK, map[string]any{jsonApp: f.deploy(f.id(), spec)})
	})
	mux.HandleFunc("GET /v2/apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, map[string]any{jsonApp: f.apps[r.PathValue("id")]})
	})
	mux.HandleFunc("PUT /v2/apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		spec, _ := read(r)["spec"].(map[string]any)
		answer(w, http.StatusOK, map[string]any{jsonApp: f.deploy(r.PathValue("id"), spec)})
	})
	mux.HandleFunc("GET /v2/apps/{id}/deployments", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, map[string]any{"deployments": f.deployments[r.PathValue("id")]})
	})
	mux.HandleFunc("GET /v2/apps/{id}/deployments/{deployment}", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"deployment": map[string]any{"phase": "ACTIVE"}})
	})
	mux.HandleFunc("POST /v2/apps/{id}/rollback/validate", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"valid": true})
	})
	mux.HandleFunc("POST /v2/apps/{id}/rollback", func(w http.ResponseWriter, r *http.Request) {
		id, to := r.PathValue("id"), read(r)["deployment_id"]
		for _, held := range f.deployments[id] {
			if held["id"] == to {
				app := f.deploy(id, held["spec"].(map[string]any))
				answer(w, http.StatusOK, map[string]any{"deployment": app["active_deployment"]})
				return
			}
		}
		answer(w, http.StatusNotFound, map[string]any{"id": "not_found"})
	})
}

// running is the image digest the fake's one app runs, and how many apps it holds.
func (f *doFake) running() (string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, app := range f.apps {
		services, _ := app["spec"].(map[string]any)["services"].([]any)
		image, _ := services[0].(map[string]any)["image"].(map[string]any)
		digest, _ := image["digest"].(string)
		return digest, len(f.apps)
	}
	return "", 0
}

// releases is how many deployments App Platform has made across the fake's apps.
func (f *doFake) releases() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, held := range f.deployments {
		n += len(held)
	}
	return n
}
