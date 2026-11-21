package server

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
)

// The headers every page and asset answer carries. Self only, and the page cannot be framed: a framed page would post
// as same-origin. Read from protect.go; no browser test has shown that attack.
const (
	viewPolicy      = "default-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	viewNotBuilt    = "The view is not built yet: run npm run build at the top of the repository, then reload this page.\n"
	viewNoSuchFile  = "there is no such file in the view"
	viewIndex       = "index.html"
	cacheRevalidate = "no-cache"
	cacheForever    = "public, max-age=31536000, immutable"
)

// PanePath is the framed console pane: the one page a guard lets Egret's product origin frame, so the console can live
// inside Egret's shell while every full page stays frame-ancestors none and X-Frame-Options DENY.
const PanePath = "/console/pane"

// The step-up prompt: the full page a guarded action sends a person to, and the address it reads the exact action of
// a challenge from. A high-risk confirmation is always this full page, never the pane.
const (
	StepUpPath      = "/console/step-up"
	StepUpChallenge = StepUpPath + "/challenge/{id}"
	StepUpDone      = StepUpPath + "/done"
)

// paneBase is the content security policy of the pane, missing only its frame-ancestors source.
const paneBase = "default-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors "

// ViewFolder gives the bundle folder as a file system that refuses a symlink leaving it. The folder is opened for each
// read, so a build that lands while the guard runs is seen.
func ViewFolder(dir string) fs.FS {
	return viewFolder{dir: dir}
}

type viewFolder struct {
	dir string
}

// Open opens one file inside the folder.
func (v viewFolder) Open(name string) (fs.File, error) {
	root, err := os.OpenRoot(v.dir)
	if err != nil {
		return nil, errNoViewFile
	}
	defer func() { _ = root.Close() }()
	file, err := root.FS().Open(name)
	if err != nil {
		return nil, errNoViewFile
	}
	return file, nil
}

var errNoViewFile = errors.New("the view holds no such file")

// refuseLeaving stops a path naming a parent folder or hiding a separator, before the mux would redirect it to
// somewhere else.
func refuseLeaving(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if leavesFolder(r.URL.Path) || hidesSeparator(r.URL.EscapedPath()) {
			writeSentence(w, http.StatusBadRequest, "this path leaves the folder it asks for, and is refused")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func leavesFolder(path string) bool {
	return strings.Contains(path, "\\") || strings.Contains("/"+path+"/", "/../")
}

func hidesSeparator(escaped string) bool {
	lower := strings.ToLower(escaped)
	return strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c")
}

func setViewHeaders(w http.ResponseWriter, cache string) {
	w.Header().Set("Content-Security-Policy", viewPolicy)
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cache)
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if s.options.View != nil && s.serveFile(w, r, viewIndex, cacheRevalidate) == nil {
		return
	}
	setViewHeaders(w, cacheRevalidate)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(viewNotBuilt))
}

// setPaneHeaders is the pane's own headers: a content security policy whose frame-ancestors names only Egret's product
// origin, or none when none is set, and no X-Frame-Options DENY so the one named origin may frame it; the full-page
// headers are left untouched.
func setPaneHeaders(w http.ResponseWriter, cache, origin string) {
	source := "'none'"
	if origin != "" {
		source = origin
	}
	w.Header().Set("Content-Security-Policy", paneBase+source)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cache)
}

// pane serves the built bundle in its framed form, letting only Egret's product origin frame it.
func (s *Server) pane(w http.ResponseWriter, r *http.Request) {
	if s.options.View != nil {
		if data, info, err := s.readView(viewIndex); err == nil {
			setPaneHeaders(w, cacheRevalidate, s.options.PaneOrigin)
			http.ServeContent(w, r, viewIndex, info.ModTime(), bytes.NewReader(data))
			return
		}
	}
	setPaneHeaders(w, cacheRevalidate, s.options.PaneOrigin)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(viewNotBuilt))
}

// mountStepUp serves the step-up prompt and the action of a challenge when the guard has a step-up gate.
func (s *Server) mountStepUp(mux routeMux) {
	if s.options.StepUp != nil {
		mux.HandleFunc("GET "+StepUpPath, s.stepUpPage)
		mux.HandleFunc("GET "+StepUpDone, s.stepUpPage)
		mux.HandleFunc("GET "+StepUpChallenge, s.stepUpAction)
	}
}

// stepUpPage serves the step-up prompt, and the page a step-up sign-in returns to, as a full page framed by nobody;
// the returned page tells the console page that opened it how the step-up ended, by the challenge id alone.
func (s *Server) stepUpPage(w http.ResponseWriter, r *http.Request) {
	s.page(w, r)
}

// stepUpAction answers the exact action a challenge is bound to, to the person it was made for only, so the prompt
// restates which secret, which approver change or which approval it confirms. It never answers a confirmation.
func (s *Server) stepUpAction(w http.ResponseWriter, r *http.Request) {
	setViewHeaders(w, "no-store")
	person, signedIn := s.options.Console.Session(r)
	record, err := s.options.StepUp.Bound(r.Context(), r.PathValue("id"))
	if !signedIn || err != nil || record.Person != person.Name() {
		writeSentence(w, http.StatusNotFound, "there is no such step-up challenge for you")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind": record.Kind, "target": record.Target, "expiresAt": record.ExpiresAt.UTC(), "used": record.Used,
		"start": StepUpStart(r.PathValue("id")),
	})
}

// StepUpStart is where the prompt sends a person to confirm a challenge: the console sign-in, asked to sign them in
// again and bound to that one challenge.
func StepUpStart(challenge string) string {
	return console.StartPath + "?challenge=" + url.QueryEscape(challenge)
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if strings.HasSuffix(name, "/") || !fs.ValidPath(name) || s.options.View == nil {
		s.noRoute(w, r)
		return
	}
	if s.serveFile(w, r, name, cacheForever) != nil {
		writeSentence(w, http.StatusNotFound, viewNoSuchFile)
	}
}

// readView reads one regular file of the bundle, or says it could not.
func (s *Server) readView(name string) ([]byte, fs.FileInfo, error) {
	info, err := fs.Stat(s.options.View, name)
	if err != nil || info.IsDir() {
		return nil, nil, errNoViewFile
	}
	data, err := fs.ReadFile(s.options.View, name)
	if err != nil {
		return nil, nil, errNoViewFile
	}
	return data, info, nil
}

// serveFile answers one regular file of the bundle, or writes nothing and says it could not.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, name, cache string) error {
	data, info, err := s.readView(name)
	if err != nil {
		return errNoViewFile
	}
	setViewHeaders(w, cache)
	http.ServeContent(w, r, name, info.ModTime(), bytes.NewReader(data))
	return nil
}
