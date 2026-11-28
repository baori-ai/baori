package digitalocean_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fake is an httptest server that answers the DigitalOcean API shapes the driver uses. Every shape was read on
// 28 November 2026 from the official digitalocean/openapi specification
// (https://github.com/digitalocean/openapi, specification/resources/apps, databases, projects and registry) and the
// App Platform pages under https://docs.digitalocean.com/products/app-platform/. Nothing here reaches DigitalOcean.
type fake struct {
	t   *testing.T
	srv *httptest.Server
	mu  sync.Mutex

	token     string
	forbidden map[string]bool
	sent      []sent
	pageSize  int
	next      int

	projects       []map[string]any
	resources      map[string][]string
	registry       string
	oldCreds       bool
	failPhase      string
	refuseRollback bool
	slow           bool
	fail           func(method, path string) bool
	garble         func(method, path string) string
	failStatus     int
	badCreds       bool
	metricResult   []any
	invalidCode    string

	apps      []*fakeApp
	databases []map[string]any
	rules     map[string][]map[string]any
	secrets   map[string]string
	plain     int
}

type sent struct {
	method, path, query string
	body                []byte
}

const fakeAccess = "fake-do-token-value"

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{
		t: t, token: fakeAccess, forbidden: map[string]bool{}, resources: map[string][]string{},
		rules: map[string][]map[string]any{}, secrets: map[string]string{},
	}
	mux := http.NewServeMux()
	f.accountRoutes(mux)
	f.projectRoutes(mux)
	f.databaseRoutes(mux)
	f.appRoutes(mux)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(mux, w, r) }))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) serve(mux *http.ServeMux, w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: body})
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		reply(w, http.StatusUnauthorized, map[string]any{"id": "unauthorized", keyMessage: "no"})
		return
	}
	for prefix := range f.forbidden {
		if strings.HasPrefix(r.URL.Path, prefix) {
			reply(w, http.StatusForbidden, map[string]any{"id": "forbidden", keyMessage: "missing scope"})
			return
		}
	}
	if f.fail != nil && f.fail(r.Method, r.URL.Path) {
		status := cmp.Or(f.failStatus, http.StatusBadRequest)
		reply(w, status, map[string]any{"id": "bad_request", keyMessage: "refused"})
		return
	}
	if f.garble != nil && f.garble(r.Method, r.URL.Path) != "" {
		_, _ = w.Write([]byte(f.garble(r.Method, r.URL.Path)))
		return
	}
	mux.ServeHTTP(w, r)
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func notFound(w http.ResponseWriter) {
	reply(w, http.StatusNotFound, map[string]any{"id": "not_found", keyMessage: "gone"})
}

func decode(r *http.Request) map[string]any {
	var out map[string]any
	_ = json.NewDecoder(r.Body).Decode(&out)
	return out
}

func (f *fake) id(kind string) string {
	f.next++
	return fmt.Sprintf("%08x-0000-4000-8000-%012x", len(kind)*4096+f.next, f.next)
}

func (f *fake) page(w http.ResponseWriter, r *http.Request, key string, items []any) {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if f.pageSize > 0 {
		size = f.pageSize
	}
	number, _ := strconv.Atoi(r.URL.Query().Get("page"))
	number = max(number, 1)
	from := min((number-1)*size, len(items))
	to := min(from+size, len(items))
	out := map[string]any{key: append([]any{}, items[from:to]...)}
	if to < len(items) {
		next := fmt.Sprintf("%s%s?page=%d&per_page=%d", f.srv.URL, r.URL.Path, number+1, size)
		out["links"] = map[string]any{"pages": map[string]any{"next": next}}
	}
	reply(w, http.StatusOK, out)
}

func (f *fake) accountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/account", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"account": map[string]any{keyStatus: "active"}})
	})
	mux.HandleFunc("GET /v2/monitoring/metrics/apps/{name}", func(w http.ResponseWriter, r *http.Request) {
		value := map[string]string{"cpu_percentage": "12.5", "memory_percentage": "40"}[r.PathValue("name")]
		result := []any{map[string]any{keyValues: []any{[]any{1, "1"}, []any{2, value}}}}
		if f.metricResult != nil {
			result = f.metricResult
		}
		reply(w, http.StatusOK, map[string]any{"status": "success", "data": map[string]any{"result": result}})
	})
	mux.HandleFunc("GET /v2/registry", func(w http.ResponseWriter, _ *http.Request) {
		if f.registry == "" {
			notFound(w)
			return
		}
		reply(w, http.StatusOK, map[string]any{"registry": map[string]any{"name": f.registry}})
	})
	mux.HandleFunc("POST /v2/registry", func(w http.ResponseWriter, r *http.Request) {
		f.registry = decode(r)["name"].(string)
		reply(w, http.StatusCreated, map[string]any{"registry": map[string]any{"name": f.registry}})
	})
	mux.HandleFunc("GET /v2/registries/{name}/docker-credentials", func(w http.ResponseWriter, _ *http.Request) {
		if f.oldCreds {
			notFound(w)
			return
		}
		f.credentials(w)
	})
	mux.HandleFunc("GET /v2/registry/docker-credentials", func(w http.ResponseWriter, _ *http.Request) {
		f.credentials(w)
	})
}

func (f *fake) credentials(w http.ResponseWriter) {
	auth := "bW9ja191c2VyOmZha2UtcHVzaC1wYXNzd29yZA=="
	if f.badCreds {
		auth = "bm8tY29sb24="
	}
	reply(w, http.StatusOK, map[string]any{"auths": map[string]any{"registry.example": map[string]any{"auth": auth}}})
}

func (f *fake) count(method, prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, one := range f.sent {
		if one.method == method && strings.HasPrefix(one.path, prefix) {
			n++
		}
	}
	return n
}
