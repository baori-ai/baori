package server_test

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/server"
)

const (
	pageText  = "<!doctype html><title>Baori</title>"
	assetPath = "/assets/index-abc.js"
	hostLocal = "127.0.0.1:4317"
)

func viewFiles() fstest.MapFS {
	return fstest.MapFS{
		"index.html":          {Data: []byte(pageText)},
		"assets/index-abc.js": {Data: []byte("export {}")},
	}
}

func viewServe(view fs.FS, host, target string) *httptest.ResponseRecorder {
	api := server.New(server.Options{View: view})
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+hostLocal+"/", http.NoBody)
	r.Header.Set("Authorization", devBearer)
	r.URL.Path = ""
	parsed := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, http.NoBody)
	parsed.Header.Set("Authorization", devBearer)
	r.URL = parsed.URL
	r.RequestURI = target
	r.Host = host
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, r)
	return w
}

// @obligation AC-11
// TestAC11TheBuiltPaneIsServedFramedByOnlyEgretsOrigin serves the built bundle at the pane route with Egret's product
// origin in frame-ancestors and no X-Frame-Options, so only Egret may frame it.
func TestAC11TheBuiltPaneIsServedFramedByOnlyEgretsOrigin(t *testing.T) {
	const egret = "https://egret.example"
	api := server.New(server.Options{View: viewFiles(), PaneOrigin: egret})
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+hostLocal+server.PanePath,
		http.NoBody)
	r.Header.Set("Authorization", devBearer)
	r.Host = hostLocal
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Body.String() != pageText {
		t.Fatalf("got %d %q, want the framed page", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors "+egret) ||
		w.Header().Get("X-Frame-Options") != "" {
		t.Errorf("the pane headers were %q and %q", w.Header().Get("Content-Security-Policy"),
			w.Header().Get("X-Frame-Options"))
	}
}

func TestABuiltViewServesThePageAndItsAssets(t *testing.T) {
	page := viewServe(viewFiles(), hostLocal, "/")
	if page.Code != http.StatusOK || page.Body.String() != pageText {
		t.Fatalf("got %d %q, want the page", page.Code, page.Body.String())
	}
	if !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Errorf("got the type %q, want html", page.Header().Get("Content-Type"))
	}
	asset := viewServe(viewFiles(), hostLocal, assetPath)
	if asset.Code != http.StatusOK || asset.Body.String() != "export {}" {
		t.Errorf("got %d %q, want the asset", asset.Code, asset.Body.String())
	}
}

func TestAnUnbuiltViewSaysSoInOneSentenceWithNoDiskPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not-there")
	for name, view := range map[string]fs.FS{
		"no flag":   nil,
		"no folder": server.ViewFolder(missing),
		"no index":  fstest.MapFS{"assets/a.js": {Data: []byte("x")}},
	} {
		t.Run(name, func(t *testing.T) {
			w := viewServe(view, hostLocal, "/")
			body := w.Body.String()
			if w.Code != http.StatusServiceUnavailable || !strings.Contains(body, "npm run build") {
				t.Errorf("got %d %q, want 503 naming the build", w.Code, body)
			}
			if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
				t.Errorf("got the type %q, want plain text", w.Header().Get("Content-Type"))
			}
			if strings.Contains(body, missing) || strings.Count(strings.TrimSpace(body), "\n") != 0 {
				t.Errorf("got %q, want one line naming no disk path", body)
			}
		})
	}
}

func TestAPathLeavingTheFolderIsRefusedInASentence(t *testing.T) {
	for _, target := range []string{
		"/assets/../../secret",
		"/assets/..%2f..%2fsecret",
		"/assets/%2e%2e/%2e%2e/secret",
		"/assets/..%5csecret",
	} {
		t.Run(target, func(t *testing.T) {
			w := viewServe(viewFiles(), hostLocal, target)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "refused") {
				t.Errorf("got %d %q, want a refusal", w.Code, w.Body.String())
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("a CORS header was added")
			}
		})
	}
}

func TestASymlinkOutOfTheFolderIsRefusedAndNamesNoDiskPath(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.js"), []byte("secret"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	bundle := t.TempDir()
	if err := os.Mkdir(filepath.Join(bundle, "assets"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "assets", "real.js"), []byte("real"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	link := filepath.Join(bundle, "assets", "out.js")
	if err := os.Symlink(filepath.Join(outside, "secret.js"), link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	view := server.ViewFolder(bundle)
	if got := viewServe(view, hostLocal, "/assets/real.js"); got.Body.String() != "real" {
		t.Errorf("got %q, want the real file", got.Body.String())
	}
	w := viewServe(view, hostLocal, "/assets/out.js")
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("got %d %q, want a refusal", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), bundle) {
		t.Errorf("got %q, want no disk path", w.Body.String())
	}
}

func TestAFolderPathListsNothing(t *testing.T) {
	w := viewServe(viewFiles(), hostLocal, "/assets/")
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "index-abc") {
		t.Errorf("got %d %q, want nothing listed", w.Code, w.Body.String())
	}
}

func TestAForeignHostGetsNoPageOrAssetAndNoCORSHeader(t *testing.T) {
	for _, target := range []string{"/", assetPath} {
		w := viewServe(viewFiles(), "guard.example:4317", target)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", target, w.Code)
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: a CORS header was added", target)
		}
	}
}

func TestThePageAndAssetsCarryTheFramePolicyAndTheirCachePolicy(t *testing.T) {
	page := viewServe(viewFiles(), hostLocal, "/")
	policy := page.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(policy, want) {
			t.Errorf("got the policy %q, want %q", policy, want)
		}
	}
	if page.Header().Get("X-Frame-Options") != denyFraming {
		t.Errorf("got %q, want DENY", page.Header().Get("X-Frame-Options"))
	}
	if page.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("got %q, want the page revalidated", page.Header().Get("Cache-Control"))
	}
	asset := viewServe(viewFiles(), hostLocal, assetPath)
	if !strings.Contains(asset.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("got %q, want the asset cached long", asset.Header().Get("Cache-Control"))
	}
	if asset.Header().Get("X-Frame-Options") != denyFraming {
		t.Errorf("the asset has no frame header")
	}
}

func TestAC36AMissingAssetOrAFolderNamedWithoutItsSlashIsNotFound(t *testing.T) {
	files := viewFiles()
	files["assets/fonts/a.woff2"] = &fstest.MapFile{Data: []byte("font")}
	for _, target := range []string{"/assets/fonts", "/assets/gone.js"} {
		if w := viewServe(files, hostLocal, target); w.Code != http.StatusNotFound {
			t.Errorf("%s gave %d, want not found", target, w.Code)
		}
	}
}
