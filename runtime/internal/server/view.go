package server

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"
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

// serveFile answers one regular file of the bundle, or writes nothing and says it could not.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, name, cache string) error {
	info, err := fs.Stat(s.options.View, name)
	if err != nil {
		return errNoViewFile
	}
	if info.IsDir() {
		return errNoViewFile
	}
	data, err := fs.ReadFile(s.options.View, name)
	if err != nil {
		return errNoViewFile
	}
	setViewHeaders(w, cache)
	http.ServeContent(w, r, name, info.ModTime(), bytes.NewReader(data))
	return nil
}
