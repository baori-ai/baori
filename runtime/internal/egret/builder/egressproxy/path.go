package egressproxy

import (
	"net/http"
	"regexp"
	"strings"
)

// maxPath is the longest request path a build may ask the registry for.
const maxPath = 1024

// fetchPaths is the shape of every package fetch: npm package metadata (/name, /@scope/name, /@scope%2fname), npm
// tarballs (/name/-/name-1.0.0.tgz, scoped too) and the pip simple index and its files. Nothing else on the
// registry, and no query string, passes.
type fetchPaths struct {
	shapes []*regexp.Regexp
}

func newFetchPaths() fetchPaths {
	const name = `[A-Za-z0-9][A-Za-z0-9._~-]*`
	scope := `@` + name
	return fetchPaths{shapes: []*regexp.Regexp{
		regexp.MustCompile(`^/(` + scope + `(/|%2[fF]))?` + name + `$`),
		regexp.MustCompile(`^/(` + scope + `/)?` + name + `/-/(` + scope + `/)?` + name + `\.tgz$`),
		regexp.MustCompile(`^/simple/(` + name + `/)?$`),
		regexp.MustCompile(`^/packages/[A-Za-z0-9._~+/-]+\.(whl|tar\.gz|zip)$`),
	}}
}

// allows reports whether a request inside the registry tunnel is a package fetch: GET or HEAD, an origin-form path
// of a fetch shape, no query, and no dot segment that could walk out of it.
func (f fetchPaths) allows(method, requestURI string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	if !plainPath(requestURI) {
		return false
	}
	for _, shape := range f.shapes {
		if shape.MatchString(requestURI) {
			return true
		}
	}
	return false
}

// plainPath reports whether a path is short, has no query, fragment or backslash, and no empty or dot segment.
func plainPath(requestURI string) bool {
	if len(requestURI) > maxPath || strings.ContainsAny(requestURI, "?#\\") || strings.Contains(requestURI, "//") {
		return false
	}
	for segment := range strings.SplitSeq(strings.TrimPrefix(requestURI, "/"), "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// pathShape is what a logged path may look like; anything else is logged as unnamed.
var pathShape = regexp.MustCompile(`^/[A-Za-z0-9._~@%+/:-]{0,200}$`)

// loggedPath is the path part of what a build asked for, without its query, as it may be logged.
func loggedPath(requestURI string) string {
	path, _, _ := strings.Cut(requestURI, "?")
	path, _, _ = strings.Cut(path, "#")
	if path == "" {
		return ""
	}
	if !pathShape.MatchString(path) {
		return "an unnamed path"
	}
	return path
}
