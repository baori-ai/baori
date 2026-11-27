// Package pages is the one page shell every server page of the runtime road renders through (FR-14): the Go live and
// widening pages, the passkey enrolment page, the viewing link page, their refusals and not-found pages. It is copied
// from internal/mailconfirm: html/template only, embedded templates, the @baori/tokens stylesheet, one shared footer
// partial that says "Baori by Eliyce", and headers that are never cached, never framed and allow only this server's
// own scripts, each named by its sha256. Page scripts are static files under pages/static, served by Assets.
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

// Footer is the line every server page carries.
const Footer = "Baori by Eliyce"

// notFoundSentence is the sentence of a page this server does not have.
const notFoundSentence = "This page does not exist on this server. Check the link and open it again."

//go:embed layout.html footer.html page.css static
var files embed.FS

// Page is one server page: its title, its body (already safe HTML the caller built with html/template), the name of
// its script under pages/static (empty for none) and the refusal it shows, if any.
type Page struct {
	Title   string
	Body    template.HTML
	Script  string
	Refusal *Refusal
}

// Refusal is a refusal a page shows: its code and the one sentence that says the fix.
type Refusal struct {
	Code, Sentence string
}

// view is what the layout reads: the page and, when it has a script, the script's path and sha256.
type view struct {
	Page
	ScriptPath string
	ScriptHash string
}

// layout parses the layout and the footer partial once.
func layout() *template.Template {
	return template.Must(template.New("layout.html").ParseFS(files, "layout.html", "footer.html"))
}

// Render writes a page with its status through the shared layout and headers. A script that is not a file under
// pages/static is a bug of the page: the page is answered as a 500 refusal rather than without its script.
func Render(w http.ResponseWriter, status int, page Page) {
	v := view{Page: page}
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
	headers(w, v.ScriptHash)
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

// headers are every page's: never cached, never framed, never indexed, no referrer, and a policy that allows this
// server's own files and, by its hash, the one script the page names.
func headers(w http.ResponseWriter, scriptHash string) {
	scripts := "script-src 'self'"
	if scriptHash != "" {
		scripts += " '" + scriptHash + "'"
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; "+scripts+"; frame-ancestors 'none'; base-uri 'none'; "+
		"form-action 'self'")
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
