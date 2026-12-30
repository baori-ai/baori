package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
)

// The fake's own names and values; the tokens are made-up strings the fake checks, not credentials.
//
//nolint:gosec // fake values for the httptest fake
const (
	gcpProject = "acme-project-1"
	gcpRegion  = "europe-west1"
	gcpToken   = "fake-gcp-token"
	gcpRepo    = "europe-west1-docker.pkg.dev/" + gcpProject + "/" + gcp.RepositoryID + "/agent"
	gcpPinned  = "TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION"
)

// gcpRevision is one Cloud Run revision of a service: its name and the image it runs.
type gcpRevision struct{ name, image string }

// gcpFake is an httptest stand-in, behind the driver's one endpoint seam, for the Google APIs a deploy reaches: the
// OAuth token exchange, testIamPermissions, Artifact Registry, Cloud SQL, Cloud Run services, revisions and jobs, and
// Cloud Scheduler. Resources are kept by path as written; a create of a held one answers 409 and every long-running
// operation is done when read. The shapes follow the REST references under
// https://cloud.google.com/run/docs/reference/rest and https://cloud.google.com/sql/docs/postgres/admin-api/rest
// (read 28 November 2026); nothing reaches Google.
type gcpFake struct {
	mu        sync.Mutex
	srv       *httptest.Server
	next      int
	docs      map[string]map[string]any
	revisions map[string][]gcpRevision
	serving   map[string]string
	writeLog
}

func newGCPFake(t *testing.T, b *bench) *gcpFake {
	t.Helper()
	f := &gcpFake{docs: map[string]map[string]any{}, revisions: map[string][]gcpRevision{}, serving: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	b.env[gcp.EndpointKey] = f.srv.URL
	b.env[prefix+gcp.KeyEnv] = serviceAccountKey(t)
	b.env[KeyGCPBaseImage] = gcpRepo
	return f
}

// serviceAccountKey is a key file of the shape Google gives, with an RSA key made for this test alone.
func serviceAccountKey(t *testing.T) string {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": gcpProject, "private_key_id": "fake-key-id",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE " + "KEY", Bytes: der})),
		"client_email": "deployer@" + gcpProject + ".iam.gserviceaccount.com",
	})
	return string(key)
}

func (f *gcpFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := r.URL.Path
	switch {
	case path == "/token":
		answer(w, http.StatusOK, map[string]any{"access_token": gcpToken, "expires_in": 3600, "token_type": "Bearer"})
	case r.Header.Get("Authorization") != "Bearer "+gcpToken:
		answer(w, http.StatusUnauthorized, map[string]any{jsonError: map[string]any{jsonCode: 401}})
	case strings.Contains(path, "/operations/"):
		answer(w, http.StatusOK, map[string]any{"done": true, jsonStatus: "DONE"})
	case strings.HasSuffix(path, ":testIamPermissions"):
		answer(w, http.StatusOK, read(r))
	case r.Method == http.MethodGet:
		f.get(w, path)
	default:
		f.add(r.Method + " " + path)
		f.write(w, r, path)
	}
}

func (f *gcpFake) get(w http.ResponseWriter, path string) {
	if service, found := strings.CutSuffix(path, "/revisions"); found {
		list := []any{}
		for i, one := range f.revisions[service] {
			list = append(list, map[string]any{
				jsonName: service + "/revisions/" + one.name, "createTime": fmt.Sprintf("2026-11-28T10:00:%02dZ", i),
				"containers": []any{map[string]any{"image": one.image}},
			})
		}
		answer(w, http.StatusOK, map[string]any{"revisions": list})
		return
	}
	held, found := f.docs[path]
	if kind := path[strings.LastIndex(path, "/")+1:]; !found && slices.Contains(gcpLists(), kind) {
		answer(w, http.StatusOK, map[string]any{kind: f.under(path), "items": f.under(path)})
		return
	}
	if !found {
		answer(w, http.StatusNotFound, map[string]any{jsonError: map[string]any{jsonCode: 404}})
		return
	}
	held = maps.Clone(held)
	if serving := f.serving[path]; serving != "" {
		held["trafficStatuses"] = []any{map[string]any{"revision": serving, "percent": 100}}
	}
	answer(w, http.StatusOK, held)
}

func gcpLists() []string { return []string{"services", "jobs", "repositories", "instances"} }

// under is every document one level below a list's path, each named by its own path.
func (f *gcpFake) under(path string) []any {
	list := []any{}
	for held, one := range f.docs {
		if name, below := strings.CutPrefix(held, path+"/"); below && !strings.Contains(name, "/") {
			one = maps.Clone(one)
			one[jsonName] = held
			list = append(list, one)
		}
	}
	return list
}

func (f *gcpFake) write(w http.ResponseWriter, r *http.Request, path string) {
	body := read(r)
	if strings.Contains(path, ":") {
		answer(w, http.StatusOK, map[string]any{})
		return
	}
	if r.Method == http.MethodPost {
		name := r.URL.Query().Get("serviceId") + r.URL.Query().Get("jobId") + r.URL.Query().Get("repositoryId")
		if name == "" {
			name, _ = body[jsonName].(string)
		}
		path += "/" + name
		if _, held := f.docs[path]; held {
			answer(w, http.StatusConflict, map[string]any{jsonError: map[string]any{jsonCode: 409}})
			return
		}
		f.docs[path] = map[string]any{}
	}
	maps.Copy(f.docs[path], body)
	f.revise(path, body)
	f.next++
	answer(w, http.StatusOK, map[string]any{jsonName: fmt.Sprintf("operations/op%d", f.next)})
}

// revise gives a service a new revision when its image changes, and moves its traffic as the body asks.
func (f *gcpFake) revise(path string, body map[string]any) {
	if !strings.Contains(path, "/services/") {
		return
	}
	image := imageIn(f.docs[path])
	held := f.revisions[path]
	if len(held) == 0 || held[len(held)-1].image != image {
		held = append(held, gcpRevision{name: fmt.Sprintf("agent-%05d", len(held)+1), image: image})
		f.revisions[path] = held
	}
	traffic, _ := body["traffic"].([]any)
	if len(traffic) == 0 {
		return
	}
	target, _ := traffic[0].(map[string]any)
	f.serving[path] = held[len(held)-1].name
	if target["type"] == gcpPinned {
		f.serving[path], _ = target["revision"].(string)
	}
}

func imageIn(service map[string]any) string {
	template, _ := service["template"].(map[string]any)
	containers, _ := template["containers"].([]any)
	if len(containers) == 0 {
		return ""
	}
	image, _ := containers[0].(map[string]any)["image"].(string)
	return image
}

// running is the image the one service's traffic goes to, and how many services the fake holds.
func (f *gcpFake) running() (string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	image, services := "", 0
	for path, serving := range f.serving {
		services++
		for _, one := range f.revisions[path] {
			if one.name == serving {
				image = one.image
			}
		}
	}
	return image, services
}

// releases is how many revisions Cloud Run has made across the fake's services.
func (f *gcpFake) releases() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, held := range f.revisions {
		n += len(held)
	}
	return n
}
