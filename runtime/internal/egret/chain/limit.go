package chain

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// limitWindow is the window the per-caller upload count runs over.
const limitWindow = time.Minute

// ipv6Block is the prefix length one IPv6 caller is counted by.
const ipv6Block = 64

// maxCallers bounds how many callers the limiter remembers before it drops those with no upload in the window.
const maxCallers = 4096

// Limiter is one route's upload limiter: at most PerMinute uploads started by one caller, its remote address, in any
// minute, and at most InFlight uploads running on the server at once. When PerPage is above zero it also allows at most
// PerPage starts from all callers together in any minute. It reads time from its clock alone.
type Limiter struct {
	PerMinute int
	PerPage   int
	InFlight  int
	Clock     seams.Clock
	mu        sync.Mutex
	starts    map[string][]time.Time
	page      []time.Time
	running   int
}

// NewLimiter is a limiter with the route defaults: 6 uploads a minute per caller and 2 in flight.
func NewLimiter(clock seams.Clock) *Limiter {
	return &Limiter{PerMinute: UploadsPerMinute, InFlight: UploadsInFlight, Clock: clock}
}

// Take starts one upload for a caller and gives the function that ends it, or false when the caller started PerMinute
// uploads in the last minute or InFlight uploads are running. An upload started exactly a minute ago no longer counts.
func (l *Limiter) Take(caller string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Clock.Now()
	if l.starts == nil || len(l.starts) >= maxCallers {
		l.starts = l.recent(now)
	}
	starts := within(l.starts[caller], now)
	l.page = within(l.page, now)
	if len(starts) >= l.PerMinute || l.running >= l.InFlight || (l.PerPage > 0 && len(l.page) >= l.PerPage) {
		l.starts[caller] = starts
		return nil, false
	}
	l.starts[caller] = append(starts, now)
	l.page = append(l.page, now)
	l.running++
	var once sync.Once
	return func() { once.Do(l.done) }, true
}

// Left reports whether a caller could start one more upload in this window, and changes nothing: a route that needs a
// second start to finish asks it before the first one does any work. It leaves out the uploads running at once, which
// end by themselves.
func (l *Limiter) Left(caller string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Clock.Now()
	return len(within(l.starts[caller], now)) < l.PerMinute &&
		(l.PerPage == 0 || len(within(l.page, now)) < l.PerPage)
}

func (l *Limiter) done() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running--
}

// recent keeps the callers with an upload in the window.
func (l *Limiter) recent(now time.Time) map[string][]time.Time {
	kept := map[string][]time.Time{}
	for caller, starts := range l.starts {
		if recent := within(starts, now); len(recent) > 0 {
			kept[caller] = recent
		}
	}
	return kept
}

func within(starts []time.Time, now time.Time) []time.Time {
	var recent []time.Time
	for _, at := range starts {
		if now.Sub(at) < limitWindow {
			recent = append(recent, at)
		}
	}
	return recent
}

// Limit answers 429 too-many-uploads when the limiter refuses the caller, and otherwise runs the handler and ends the
// upload when it returns.
func Limit(route Route, limiter *Limiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done, ok := limiter.Take(CallerOf(r))
		if !ok {
			WriteRefusal(w, route.Refuse(CodeTooManyUploads))
			return
		}
		defer done()
		next.ServeHTTP(w, r)
	})
}

// CallerOf is the caller's remote address without its port. An IPv6 caller counts by its /64, the block one site is
// given, so a caller cannot dodge the limit by moving to another address of its own block.
func CallerOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || addr.Unmap().Is4() {
		return host
	}
	return netip.PrefixFrom(addr.WithZone(""), ipv6Block).Masked().String()
}
