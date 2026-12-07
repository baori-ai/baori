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
	"io/fs"
	"log/slog"
	"net/http"
	"path"
)

// The paths the shell's stylesheets and scripts are served at.
const (
	Prefix       = "/_baori/v1/pages/"
	StylePath    = Prefix + "style/page.css"
	TokensPath   = Prefix + "style/tokens.css"
	StaticPrefix = Prefix + "static/"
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

//go:embed layout.html footer.html page.css static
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

// Refused writes a refusal page: the code's sentence in an element with role="alert", with the status.
func Refused(w http.ResponseWriter, status int, code, sentence string) {
	Render(w, status, Page{Title: "Not done", Refusal: &Refusal{Code: code, Sentence: sentence}})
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

// Assets serves the shell's stylesheet, the @baori/tokens stylesheet from tokens (nil serves none and the page falls
// back to its own values) and the scripts under pages/static. Anything else is the not-found page. The shell's
// stylesheet is embedded at build time, so it always reads.
func Assets(tokens fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+StylePath, func(w http.ResponseWriter, _ *http.Request) {
		raw, _ := files.ReadFile("page.css")
		serve(w, "text/css; charset=utf-8", raw)
	})
	mux.HandleFunc("GET "+CompareStylePath, func(w http.ResponseWriter, _ *http.Request) {
		serve(w, "text/css; charset=utf-8", []byte(compareCSS))
	})
	mux.HandleFunc("GET "+TokensPath, func(w http.ResponseWriter, r *http.Request) {
		if tokens == nil {
			NotFound(w, r)
			return
		}
		raw, err := fs.ReadFile(tokens, "tokens.css")
		if err != nil {
			NotFound(w, r)
			return
		}
		serve(w, "text/css; charset=utf-8", raw)
	})
	mux.HandleFunc("GET "+StaticPrefix+"{name}", func(w http.ResponseWriter, r *http.Request) {
		raw, err := files.ReadFile("static/" + path.Base(r.PathValue("name")))
		if err != nil {
			NotFound(w, r)
			return
		}
		serve(w, "text/javascript; charset=utf-8", raw)
	})
	mux.HandleFunc("/", NotFound)
	return mux
}

func serve(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body) //nolint:gosec // an embedded file of this package or the operator's tokens stylesheet
}

// compareCSS is the stylesheet of the comparison and the samples pages, laid over page.css. A change is told in words
// in its own cell and by a coloured edge, never by colour alone. The table keeps its column headers; below 40rem each
// row becomes a block of its own, with the column name shown before each value, so nothing scrolls sideways at 320
// CSS px. Every colour has a fallback and sits on the surface colour at AA contrast.
const compareCSS = `.compare,
.samples {
  margin: 0 0 var(--space-4, 1rem);
}

.compare table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
}

.compare caption {
  padding: var(--space-3, 0.75rem) 0;
  text-align: left;
  font-weight: var(--weight-ui-strong, 600);
}

.compare th,
.compare td {
  padding: var(--space-3, 0.75rem);
  border-bottom: 1px solid var(--color-line, #c9d1d6);
  text-align: left;
  vertical-align: top;
}

.compare thead th {
  color: var(--color-muted, #55606a);
  font-size: var(--text-sm, 0.875rem);
}

.compare .name {
  display: block;
  color: var(--color-muted, #55606a);
  font-family: var(--font-data, ui-monospace, monospace);
  font-size: var(--text-sm, 0.875rem);
  font-weight: normal;
}

.compare .word {
  font-weight: var(--weight-ui-strong, 600);
}

.compare .change-added {
  border-left: var(--border-thick, 2px) solid var(--color-accent, #127370);
}

.compare .change-changed {
  border-left: var(--border-thick, 2px) solid var(--color-attention, #8a5a00);
}

.compare .change-removed {
  border-left: var(--border-thick, 2px) solid var(--color-danger, #b3261e);
}

.compare .group {
  margin: var(--space-4, 1rem) 0 0;
  font-size: var(--text-base, 1rem);
}

.samples article {
  margin: 0 0 var(--space-4, 1rem);
  padding: var(--space-3, 0.75rem) var(--space-4, 1rem);
  border: 1px solid var(--color-line, #c9d1d6);
  border-radius: var(--radius-md, 0.5rem);
  background: var(--color-surface, #ffffff);
}

.samples h2 {
  margin: 0 0 var(--space-2, 0.5rem);
  font-size: var(--text-base, 1rem);
}

.samples pre {
  margin: 0 0 var(--space-3, 0.75rem);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-family: var(--font-data, ui-monospace, monospace);
  font-size: var(--text-sm, 0.875rem);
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
    margin: 0 0 var(--space-3, 0.75rem);
    border: 1px solid var(--color-line, #c9d1d6);
    background: var(--color-surface, #ffffff);
  }

  .compare td {
    border-bottom: 0;
    padding: var(--space-2, 0.5rem) var(--space-3, 0.75rem);
  }

  .compare td::before {
    content: attr(data-column);
    display: block;
    color: var(--color-muted, #55606a);
    font-size: var(--text-sm, 0.875rem);
  }
}
`
