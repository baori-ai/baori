package server

import (
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// protect refuses what a web page could send to a guard on this machine, because an approver's name is only as good as
// the guard being local: a Host that is not loopback (DNS rebinding), a cross-origin browser request, and a POST that
// is not JSON (a form or text body needs no preflight).
func (s *Server) protect(next http.Handler) http.Handler {
	origins := http.NewCrossOriginProtection()
	origins.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeSentence(w, http.StatusForbidden, "a request from another origin is refused")
	}))
	checked := origins.Handler(requireJSON(next))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.options.AllowRemote && !loopbackHost(r.Host) {
			writeSentence(w, http.StatusForbidden, "this guard answers on a loopback address only, not on "+r.Host)
			return
		}
		checked.ServeHTTP(w, r)
	})
}

func requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !isJSON(r.Header.Get("Content-Type")) {
			writeSentence(w, http.StatusUnsupportedMediaType, "a POST must have the content type application/json")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	return err == nil && media == "application/json"
}

func loopbackHost(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	if name == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(name)
	return err == nil && address.Unmap().IsLoopback()
}
