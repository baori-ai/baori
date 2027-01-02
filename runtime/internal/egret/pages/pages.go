// Package pages is the one page shell every server page of the runtime road renders through (FR-14): the Go live and
// widening pages, the passkey enrolment page, the viewing link page, their refusals and not-found pages. It is copied
// from internal/mailconfirm: html/template only, embedded templates, the @baori/tokens stylesheet, one shared footer
// partial that says "Baori by Eliyce" (with the top product's name on a linked server, see Configure), and headers
// that are never cached, never framed (the names page alone may be framed by one https origin, see FrameOrigin) and
// allow only this server's own scripts, each named by its sha256. Page scripts are static files under pages/static,
// served by Assets.
package pages

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"html/template"
	"log/slog"
	"net/http"
	"path"
)

// The paths the shell's stylesheets, scripts and typeface are served at.
const (
	Prefix       = "/_baori/v1/pages/"
	StylePath    = Prefix + "style/page.css"
	TokensPath   = Prefix + "style/tokens.css"
	StaticPrefix = Prefix + "static/"
	FontsPrefix  = Prefix + "fonts/"
)

// CompareScript is the script of the comparison and the samples pages under pages/static: the one view-link script
// the names page runs too, which draws by the page's data-kind. CompareStylePath is the stylesheet those two pages link
// on top of the shell's. The shell names the script by its sha256 in the page's Content-Security-Policy, as it does for
// every page script, and the pages carry no inline script and no inline style.
const (
	CompareScript    = "view.js"
	CompareStylePath = Prefix + "style/compare.css"
)

// Footer is the line every server page carries.
const Footer = "Baori by Eliyce"

// notFoundSentence is the sentence of a page this server does not have.
const notFoundSentence = "This page does not exist on this server. Check the link and open it again."

// The brand files are copies, as an embed cannot leave this module: the tokens stylesheet of packages/tokens and the
// typeface of packages/view with its licence. TestAC9TheBrandFilesEqualTheirSources holds each equal to its source.
//
//go:generate cp ../../../../packages/tokens/src/tokens.css tokens.css
//go:generate cp ../../../../packages/view/public/fonts/jakarta-body.ttf fonts/jakarta-body.ttf
//go:generate cp ../../../../packages/view/public/fonts/jakarta-semibold.ttf fonts/jakarta-semibold.ttf
//go:generate cp ../../../../packages/view/public/fonts/plusjakartasans-ofl.txt fonts/plusjakartasans-ofl.txt

//go:embed layout.html footer.html page.css tokens.css fonts static
var files embed.FS

// Page is one server page: its title, its body (already safe HTML the caller built with html/template), the name of
// its script under pages/static (empty for none), the refusal it shows, if any, the one https origin allowed to frame
// it (empty for none; only the names page sets it) and whether it fills a narrow screen rather than sitting as a
// bottom sheet.
type Page struct {
	Title       string
	Body        template.HTML
	Script      string
	Refusal     *Refusal
	FrameOrigin string
	Full        bool
}

// Refusal is a refusal a page shows: its code and the one sentence that says the fix.
type Refusal struct {
	Code, Sentence string
}

// view is what the layout reads: the page, when it has a script the script's path and sha256, and the footer brand.
type view struct {
	Page
	ScriptPath string
	ScriptHash string
	Product    string
}

// layout parses the layout and the footer partial once.
func layout() *template.Template {
	return template.Must(template.New("layout.html").ParseFS(files, "layout.html", "footer.html"))
}

// Render writes a page with its status through the shared layout and headers. A script that is not a file under
// pages/static is a bug of the page: the page is answered as a 500 refusal rather than without its script.
func Render(w http.ResponseWriter, status int, page Page) {
	v := view{Page: page, Product: product()}
	if page.Script != "" {
		hash, ok := ScriptHash(page.Script)
		if !ok {
			slog.Error("a server page names a script that is not in pages/static", "script", page.Script)
			Refused(w, http.StatusInternalServerError, "page-script-missing",
				"This page could not be shown. Update the connector, then open the page again.")
			return
		}
		v.ScriptPath, v.ScriptHash = StaticPrefix+page.Script, hash
	}
	var body bytes.Buffer
	if err := layout().Execute(&body, v); err != nil {
		slog.Error("a server page did not render", "error", err)
		body.Reset()
		status = http.StatusInternalServerError
	}
	headers(w, v.ScriptHash, page.FrameOrigin)
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}

// RefusedTitle is the title of every refusal page.
const RefusedTitle = "Not done"

// Refused writes a refusal page: the code's sentence in an element with role="alert", with the status.
func Refused(w http.ResponseWriter, status int, code, sentence string) {
	Render(w, status, Page{Title: RefusedTitle, Refusal: &Refusal{Code: code, Sentence: sentence}})
}

// NotFound writes the not-found page through the same shell.
func NotFound(w http.ResponseWriter, _ *http.Request) {
	Refused(w, http.StatusNotFound, "not-found", notFoundSentence)
}

// Script is the bytes of a script under pages/static, and false for a name that is not one: the one copy of each page
// script, which the packages whose pages name it read too.
func Script(name string) ([]byte, bool) {
	if name != path.Base(name) {
		return nil, false
	}
	raw, err := files.ReadFile("static/" + name)
	return raw, err == nil
}

// ScriptHash is the CSP and integrity hash of a script under pages/static, and false for a name that is not one.
func ScriptHash(name string) (string, bool) {
	if name != path.Base(name) {
		return "", false
	}
	raw, err := files.ReadFile("static/" + name)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:]), true
}

// Assets serves the shell's stylesheets, the @baori/tokens stylesheet, the typeface with its licence and the scripts
// under pages/static. Anything else is the not-found page. Every file is embedded at build time, so the stylesheets
// always read.
func Assets() http.Handler {
	mux := http.NewServeMux()
	for from, name := range map[string]string{StylePath: "page.css", TokensPath: "tokens.css"} {
		mux.HandleFunc("GET "+from, func(w http.ResponseWriter, _ *http.Request) {
			raw, _ := files.ReadFile(name)
			serve(w, "text/css; charset=utf-8", raw)
		})
	}
	mux.HandleFunc("GET "+CompareStylePath, func(w http.ResponseWriter, _ *http.Request) {
		serve(w, "text/css; charset=utf-8", []byte(compareCSS))
	})
	mux.HandleFunc("GET "+StaticPrefix+"{name}", folder("static", func(string) string {
		return "text/javascript; charset=utf-8"
	}))
	mux.HandleFunc("GET "+FontsPrefix+"{name}", folder("fonts", func(name string) string {
		if path.Ext(name) == ".ttf" {
			return "font/ttf"
		}
		return "text/plain; charset=utf-8"
	}))
	mux.HandleFunc("/", NotFound)
	return mux
}

// folder serves the files of one embedded folder by name, each with its type, and the not-found page for any other.
func folder(dir string, typeOf func(name string) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := path.Base(r.PathValue("name"))
		raw, err := files.ReadFile(dir + "/" + name)
		if err != nil {
			NotFound(w, r)
			return
		}
		serve(w, typeOf(name), raw)
	}
}

func serve(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body) //nolint:gosec // an embedded file of this package
}

// compareCSS is the stylesheet of the comparison and the samples pages, laid over page.css. A change is told in words
// in its own cell and by a coloured edge, never by colour alone. The table keeps its column headers; below 40rem each
// row becomes a block of its own, with the column name shown before each value, so nothing scrolls sideways at 320
// CSS px. Every value is a token, as in page.css, and every colour sits on the surface colour at AA contrast.
const compareCSS = `.compare,
.samples {
  margin: 0 0 var(--space-4);
}

.compare table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
}

.compare caption {
  padding: var(--space-3) 0;
  text-align: left;
  font-weight: var(--weight-ui-strong);
}

.compare th,
.compare td {
  padding: var(--space-3);
  border-bottom: var(--border-thin) solid var(--color-line);
  text-align: left;
  vertical-align: top;
}

.compare thead th {
  color: var(--color-muted);
  font-size: var(--text-sm);
}

.compare .name {
  display: block;
  color: var(--color-muted);
  font-family: var(--font-data);
  font-size: var(--text-sm);
  font-weight: normal;
}

.compare .word {
  font-weight: var(--weight-ui-strong);
}

.compare .change-added {
  border-left: var(--border-thick) solid var(--color-accent);
}

.compare .change-changed {
  border-left: var(--border-thick) solid var(--color-attention);
}

.compare .change-removed {
  border-left: var(--border-thick) solid var(--color-danger);
}

.compare .group {
  margin: var(--space-4) 0 0;
  font-size: var(--text-base);
}

.samples article {
  margin: 0 0 var(--space-4);
  padding: var(--space-3) var(--space-4);
  border: var(--border-thin) solid var(--color-line);
  border-radius: var(--radius-md);
  background: var(--color-surface);
}

.samples h2 {
  margin: 0 0 var(--space-2);
  font-size: var(--text-base);
}

.samples pre {
  margin: 0 0 var(--space-3);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-family: var(--font-data);
  font-size: var(--text-sm);
}

@media (max-width: 40rem) {
  .compare table,
  .compare tbody,
  .compare tr,
  .compare td {
    display: block;
    width: 100%;
  }

  .compare thead {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }

  .compare tr {
    margin: 0 0 var(--space-3);
    border: var(--border-thin) solid var(--color-line);
    background: var(--color-surface);
  }

  .compare td {
    border-bottom: 0;
    padding: var(--space-2) var(--space-3);
  }

  .compare td::before {
    content: attr(data-column);
    display: block;
    color: var(--color-muted);
    font-size: var(--text-sm);
  }
}
`
