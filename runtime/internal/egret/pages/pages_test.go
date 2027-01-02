package pages

import (
	"bytes"
	"go/parser"
	"go/token"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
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
// are served with no-store, and a missing script or font and any other path are the not-found page.
func TestUE07AssetsServeTheShellFiles(t *testing.T) {
	cases := []struct {
		path   string
		status int
		want   string
	}{
		{StylePath, http.StatusOK, ".footer"},
		{TokensPath, http.StatusOK, "--color-text"},
		{StaticPrefix + "alert.js", http.StatusOK, "role=\"alert\""},
		{StaticPrefix + "missing.js", http.StatusNotFound, Footer},
		{FontsPrefix + "missing.ttf", http.StatusNotFound, Footer},
		{"/_baori/v1/pages/other", http.StatusNotFound, notFoundSentence},
	}
	for _, c := range cases {
		rec := asset(t, c.path)
		failIf(t, rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) ||
			rec.Header().Get("Cache-Control") != "no-store", "%s: got %d %q, want %d with %q", c.path, rec.Code,
			rec.Body.String(), c.status, c.want)
	}
}

// asset asks the shell for one file.
func asset(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Assets().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return rec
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
// their pages name, and a name that climbs out or is not there gives none.
func TestUE28EachPageScriptHasOneCopyHere(t *testing.T) {
	for _, name := range []string{"passkey.js", "view.js", DoneScript} {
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
}

// source reads a file of the repository this package copies from.
func source(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../../..", path)) //nolint:gosec // a fixed file of this repository
	if err != nil || len(raw) == 0 {
		t.Fatalf("reading %s: %d bytes, %v", path, len(raw), err)
	}
	return raw
}

// TestAC9TheBrandFilesEqualTheirSources proves the tokens stylesheet, the typeface and its licence are served with
// their types and are the bytes of the files they are copied from.
func TestAC9TheBrandFilesEqualTheirSources(t *testing.T) {
	const fonts = "packages/view/public/fonts/"
	for _, c := range []struct{ path, kind, from, to string }{
		{TokensPath, "text/css; charset=utf-8", "packages/tokens/src/tokens.css", "tokens.css"},
		{FontsPrefix + "jakarta-body.ttf", "font/ttf", fonts + "jakarta-body.ttf", "fonts/jakarta-body.ttf"},
		{FontsPrefix + "jakarta-semibold.ttf", "font/ttf", fonts + "jakarta-semibold.ttf", "fonts/jakarta-semibold.ttf"},
		{
			FontsPrefix + "plusjakartasans-ofl.txt", "text/plain; charset=utf-8", fonts + "plusjakartasans-ofl.txt",
			"fonts/plusjakartasans-ofl.txt",
		},
	} {
		rec := asset(t, c.path)
		failIf(t, rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != c.kind, "%s: got %d %q, want 200 %q",
			c.path, rec.Code, rec.Header().Get("Content-Type"), c.kind)
		failIf(t, !bytes.Equal(rec.Body.Bytes(), source(t, c.from)), "runtime/internal/egret/pages/%s is not %s; run: "+
			"cd runtime/internal/egret/pages && cp ../../../../%s %s, or go generate ./internal/egret/pages in runtime",
			c.to, c.from, c.from, c.to)
	}
}

// TestAC11TheLockupEqualsTheOneOfTheView proves the mark of the shell is the one the view draws: the same paths, each
// turned or mirrored the same way, hidden from a screen reader beside the word Baori.
func TestAC11TheLockupEqualsTheOneOfTheView(t *testing.T) {
	view := string(source(t, "packages/view/src/components/shell/Lockup.tsx"))
	path := regexp.MustCompile(`'(M[^']+)'`)
	parts := path.FindAllStringSubmatch(view, -1)
	bracket := path.FindStringSubmatch(string(source(t, "packages/view/src/components/bao/logo-paths.ts")))
	failIf(t, len(parts) != 2 || bracket == nil || !strings.Contains(view, "const TURNS = [0, 90, 180, 270]") ||
		!strings.Contains(view, `transform="translate(128 0) scale(-1 1)"`), "got a view lockup of another shape: %s", view)
	terrace, core := parts[0][1], parts[1][1]
	want := [][2]string{
		{`transform="rotate(0 64 64)"`, terrace},
		{`transform="rotate(90 64 64)"`, terrace},
		{`transform="rotate(180 64 64)"`, terrace},
		{`transform="rotate(270 64 64)"`, terrace},
		{"", bracket[1]},
		{`transform="translate(128 0) scale(-1 1)"`, bracket[1]},
		{`fill-rule="evenodd"`, core},
	}
	rec := httptest.NewRecorder()
	Render(rec, http.StatusOK, Page{Title: "Lockup"})
	body := strings.Join(strings.Fields(rec.Body.String()), " ")
	var got [][2]string
	for _, drawn := range regexp.MustCompile(`<path (.*?) ?d="([^"]+)" />`).FindAllStringSubmatch(body, -1) {
		got = append(got, [2]string{drawn[1], drawn[2]})
	}
	failIf(t, !slices.Equal(got, want), "got the paths %q, want the view's %q", got, want)
	failIf(t, !regexp.MustCompile(`<svg [^>]*viewBox="0 0 128 128" aria-hidden="true"[^>]*>[\s\S]*</svg>\s*Baori\s*</p>`).
		MatchString(body), "got %s, want the mark hidden beside the word Baori", body)
}

// TestFR15TheStylesheetsReadEveryValueFromAToken proves page.css and the comparison stylesheet name only tokens the
// tokens stylesheet has, with no fallback and no colour of their own.
func TestFR15TheStylesheetsReadEveryValueFromAToken(t *testing.T) {
	tokens := asset(t, TokensPath).Body.String()
	for _, path := range []string{StylePath, CompareStylePath} {
		css := asset(t, path).Body.String()
		colour := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b(rgb|hsl)a?\(`).FindString(css)
		failIf(t, colour != "", "%s holds the colour %s, want a token", path, colour)
		used := regexp.MustCompile(`var\((--[\w-]+)([^)]*)\)`).FindAllStringSubmatch(css, -1)
		failIf(t, len(used) == 0, "%s reads no token", path)
		for _, one := range used {
			failIf(t, one[2] != "", "%s gives %s a fallback %q, want none", path, one[1], one[2])
			failIf(t, !strings.Contains(tokens, "  "+one[1]+":"), "%s reads %s, which no token has", path, one[1])
		}
	}
}
