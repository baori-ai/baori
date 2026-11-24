package signin

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// pageLimit is how many sign-in page requests one source may make per tenant each minute.
const pageLimit = 20

type limiter struct {
	mu      sync.Mutex
	windows map[string]window
	swept   time.Time
}

type window struct {
	start time.Time
	count int
}

func newLimiter() *limiter {
	return &limiter{windows: map[string]window{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) >= time.Minute {
		for stale, held := range l.windows {
			if now.Sub(held.start) >= time.Minute {
				delete(l.windows, stale)
			}
		}
		l.swept = now
	}
	held := l.windows[key]
	if now.Sub(held.start) >= time.Minute {
		held = window{start: now}
	}
	held.count++
	l.windows[key] = held
	return held.count <= pageLimit
}

// source is the address a page request is counted under: the caller a proxy on the guard's own machine named, else
// the connection's address.
func source(r *http.Request) string {
	if caller, named := proxied.Caller(r); named {
		return caller.String()
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Handler serves the sign-in pages: the start page a personal link opens, the redirect page, the withdrawal, and the
// Drive Picker page. They sit outside the entries front door, since the link itself is what admits a person.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+StartPath, s.startPage)
	mux.HandleFunc("POST "+StartPath, s.startPost)
	mux.HandleFunc("GET "+BackPath, s.backPage)
	mux.HandleFunc("POST "+WithdrawPath, s.withdrawPost)
	mux.HandleFunc("GET "+PickerPath, s.pickerPage)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.limits.allow(s.cfg.Tenant+"\x00"+source(r), s.cfg.Now()) {
			render(w, http.StatusTooManyRequests, page{
				Title: "Too many tries",
				Lines: []string{"Wait a minute, then open the sign-in link again."},
			}, "")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// peek reads a link's pending sign-in without spending it.
func (s *Service) peek(link string) (store.Pending, bool) {
	pending, err := s.cfg.Store.TakePending(store.PendingLink, digest(link), s.cfg.Now())
	if err != nil {
		return store.Pending{}, false
	}
	return pending, s.cfg.Store.SavePending(pending) == nil
}

func (s *Service) startPage(w http.ResponseWriter, r *http.Request) {
	link := r.URL.Query().Get("link")
	pending, ok := s.peek(link)
	if !ok {
		render(w, http.StatusGone, outcomePage(Outcome{Kind: outcomeExpired}), "")
		return
	}
	declared, _ := s.signIn(pending.Connection)
	tool := s.cfg.Table.Driver(pending.Connection)
	render(w, http.StatusOK, page{
		Title: "Sign in to " + pending.Connection, Connection: pending.Connection, Link: link, Scopes: declared.Scopes,
		Lines: []string{"You are about to sign in to " + tool + " for the connection " + pending.Connection +
			". The tool will ask you to approve what Baori may do."},
	}, " "+origin(declared.Authorize))
}

func origin(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func (s *Service) startPost(w http.ResponseWriter, r *http.Request) {
	address, err := s.Start(r.PostFormValue("link"))
	if err != nil {
		render(w, http.StatusGone, outcomePage(Outcome{Kind: outcomeExpired}), "")
		return
	}
	headers(w, "")
	http.Redirect(w, r, address, http.StatusSeeOther) //nolint:gosec // the declared vendor address
}

func (s *Service) backPage(w http.ResponseWriter, r *http.Request) {
	outcome := s.Back(context.WithoutCancel(r.Context()), r.URL.Query())
	status := http.StatusOK
	if outcome.Kind != outcomeSignedIn && outcome.Kind != outcomeAlready {
		status = http.StatusBadRequest
	}
	render(w, status, outcomePage(outcome), "")
}
