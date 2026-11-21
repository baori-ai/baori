package framewire

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/peers"
)

// retryRefused is how long a handed-over list that was refused waits before it is offered again, so a key set that
// could not be fetched is tried again without every call paying for it.
const retryRefused = time.Minute

// feed offers the list the connector handed over to the calls list before a call is judged. The file is read again
// only when it changed, and the list verifies a new version once, so a call costs one stat. A list that does not
// verify is logged, offered again after a minute, and the last verified list stays.
type feed struct {
	path   string
	list   *peers.List
	now    func() time.Time
	logger *slog.Logger
	next   http.Handler
	mu     sync.Mutex
	seen   time.Time
	size   int64
	retry  time.Time
}

// feedOf wraps the peers route with the connector's feed, or gives the route alone when no feed is set.
func feedOf(in Inputs, list *peers.List, next http.Handler) http.Handler {
	path := in.Env(PeersFeed)
	if path == "" {
		return next
	}
	return &feed{path: filepath.Clean(path), list: list, now: in.Now, logger: in.Logger, next: next}
}

func (f *feed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.offer()
	f.next.ServeHTTP(w, r)
}

func (f *feed) offer() {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	info, err := os.Stat(f.path)
	if err != nil || (info.ModTime().Equal(f.seen) && info.Size() == f.size) || now.Before(f.retry) {
		return
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		return
	}
	if err := f.list.Offer(strings.TrimSpace(string(data)), now); err != nil {
		f.retry = now.Add(retryRefused)
		f.logger.Warn("the calls list the connector handed over was refused", slog.Any("error", err))
		return
	}
	f.seen, f.size, f.retry = info.ModTime(), info.Size(), time.Time{}
}
