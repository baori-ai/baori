package pages

import (
	"go/parser"
	"go/token"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// checkShell fails unless a rendered page carries the footer, the frozen headers and the status.
func checkShell(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	body := rec.Body.String()
	failIf(t, rec.Code != status, "got status %d, want %d", rec.Code, status)
	failIf(t, !strings.Contains(body, "Baori by Eliyce") || strings.Count(body, "<footer") != 1,
		"got %s, want the one shared footer", body)
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(csp, "default-src 'self'; script-src 'self'") ||
		!strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("got CSP %q, want the frozen policy", csp)
	}
	failIf(t, rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Frame-Options") != "DENY",
		"got headers %v, want no-store and DENY", rec.Header())
	return body
}

// @obligation UE-07
// @obligation AC-40
// @obligation AC-63
// TestUE07EveryPageRendersThroughTheShell proves a page, a refusal and the not-found page each carry the footer
// "Baori by Eliyce", the CSP with frame-ancestors 'none', no-store and DENY, a refusal's sentence sits in an element
// with role="alert", and a page body is escaped unless the caller made it safe HTML.
func TestUE07EveryPageRendersThroughTheShell(t *testing.T) {
	page := httptest.NewRecorder()
	Render(page, http.StatusOK, Page{Title: "Go live <now>", Body: template.HTML("<p>Release ready</p>")})
	body := checkShell(t, page, http.StatusOK)
	if !strings.Contains(body, "Go live &lt;now&gt;") || !strings.Contains(body, "<p>Release ready</p>") ||
		strings.Contains(body, "role=\"alert\"") || strings.Contains(body, "<script") {
		t.Fatalf("got %s, want the escaped title, the body and no alert or script", body)
	}
	refused := httptest.NewRecorder()
	Refused(refused, http.StatusConflict, "golive-not-waiting", "Release to production first.")
	body = checkShell(t, refused, http.StatusConflict)
	failIf(t, !regexp.MustCompile(`role="alert"[^>]*>Release to production first.</p>`).MatchString(body),
		"got %s, want the sentence in a role=alert element", body)
	missing := httptest.NewRecorder()
	NotFound(missing, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))
	body = checkShell(t, missing, http.StatusNotFound)
	failIf(t, !strings.Contains(body, notFoundSentence) || !strings.Contains(body, `role="alert"`),
		"got %s, want the not-found sentence as an alert", body)
}

// @obligation UE-07
// TestUE07AScriptIsAStaticFileNamedByItsHash proves a page script is served from pages/static with its sha256 in the
// CSP and the integrity attribute, and a script that is not a static file is refused rather than shown without it.
func TestUE07AScriptIsAStaticFileNamedByItsHash(t *testing.T) {
	hash, ok := ScriptHash("alert.js")
	failIf(t, !ok || !strings.HasPrefix(hash, "sha256-"), "got %q, %v, want the hash of alert.js", hash, ok)
	rec := httptest.NewRecorder()
	Render(rec, http.StatusOK, Page{Title: "Confirm", Script: "alert.js"})
	body := checkShell(t, rec, http.StatusOK)
	failIf(t, !strings.Contains(rec.Header().Get("Content-Security-Policy"), "'"+hash+"'") ||
		!strings.Contains(body, `<script src="/_baori/v1/pages/static/alert.js" integrity="`+hash+`">`),
		"got %s with CSP %q, want the script by path and hash", body, rec.Header().Get("Content-Security-Policy"))
	for _, name := range []string{"missing.js", "../layout.html", "static/alert.js"} {
		if _, ok := ScriptHash(name); ok {
			t.Fatalf("got a hash for %s, want none", name)
		}
		bad := httptest.NewRecorder()
		Render(bad, http.StatusOK, Page{Title: "Confirm", Script: name})
		if body := checkShell(t, bad, http.StatusInternalServerError); !strings.Contains(body, "page-script-missing") {
			t.Fatalf("got %s for %s, want the refusal", body, name)
		}
	}
}

// @obligation UE-07
// TestUE07AssetsServeTheShellFiles proves the shell's stylesheet, the @baori/tokens stylesheet and the static scripts
// are served with no-store, a missing token stylesheet or script is the not-found page, and any other path is too.
func TestUE07AssetsServeTheShellFiles(t *testing.T) {
	tokens := fstest.MapFS{"tokens.css": {Data: []byte(":root{--color-text:#000}")}}
	cases := []struct {
		fs     fs.FS
		path   string
		status int
		want   string
	}{
		{tokens, StylePath, http.StatusOK, ".footer"},
		{tokens, TokensPath, http.StatusOK, "--color-text"},
		{tokens, StaticPrefix + "alert.js", http.StatusOK, "role=\"alert\""},
		{nil, TokensPath, http.StatusNotFound, Footer},
		{fstest.MapFS{}, TokensPath, http.StatusNotFound, Footer},
		{tokens, StaticPrefix + "missing.js", http.StatusNotFound, Footer},
		{tokens, "/_baori/v1/pages/other", http.StatusNotFound, notFoundSentence},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		Assets(c.fs).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, c.path, nil))
		failIf(t, rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) ||
			rec.Header().Get("Cache-Control") != "no-store", "%s: got %d %q, want %d with %q", c.path, rec.Code,
			rec.Body.String(), c.status, c.want)
	}
}

// @obligation UE-07
// @obligation AC-58
// TestUE07PagesUseTheStandardLibraryAndTokensOnly proves the pages package imports the standard library alone, its
// templates load no script or stylesheet from another host, and the only stylesheets are the shell's and the tokens'.
func TestUE07PagesUseTheStandardLibraryAndTokensOnly(t *testing.T) {
	sources, _ := filepath.Glob("*.go")
	for _, source := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ImportsOnly)
		failIf(t, err != nil, "%v", err)
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			failIf(t, strings.Contains(strings.Split(path, "/")[0], "."),
				"%s imports %s, want the standard library only", source, path)
		}
	}
	for _, name := range []string{"layout.html", "footer.html"} {
		raw, err := os.ReadFile(name) //nolint:gosec // a fixed file of this package
		failIf(t, err != nil, "%v", err)
		text := string(raw)
		failIf(t, strings.Contains(text, "http://") || strings.Contains(text, "https://") ||
			strings.Contains(text, "//cdn"), "%s loads something from another host", name)
	}
	layout, _ := os.ReadFile("layout.html")
	links := regexp.MustCompile(`href="([^"]+)"`).FindAllStringSubmatch(string(layout), -1)
	failIf(t, len(links) != 2 || links[0][1] != TokensPath || links[1][1] != StylePath,
		"got stylesheets %v, want the tokens and the shell's own", links)
}

// failIf fails the test with the message when bad is true.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}

// @obligation UE-28
// TestUE28EachPageScriptHasOneCopyHere proves the passkey and view scripts are read from pages/static, the one copy
// their pages name, and a name that climbs out or is not there gives none; the diff scrolls sideways on a phone.
func TestUE28EachPageScriptHasOneCopyHere(t *testing.T) {
	for _, name := range []string{"passkey.js", "view.js"} {
		raw, ok := Script(name)
		if !ok || len(raw) == 0 {
			t.Fatalf("pages/static/%s is not there", name)
		}
	}
	for _, name := range []string{"../page.css", "missing.js"} {
		if _, ok := Script(name); ok {
			t.Fatalf("%s read as a page script", name)
		}
	}
	css, _ := os.ReadFile("page.css")
	if !strings.Contains(string(css), ".diff {\n  overflow-x: auto;") {
		t.Fatal("the diff does not scroll sideways")
	}
}
