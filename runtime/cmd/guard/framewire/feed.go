package framewire

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

// retryRefused is how long a feed that was refused waits before it is read again, so a feed that cannot be verified is
// not logged and re-checked on every call.
const retryRefused = time.Minute

// PolicyFeed is the policy feed the connector writes (HT-6), read by the guard from a read-only volume. The guard
// trusts nothing unsigned in it: policyfeed re-checks the signed trust policy and each people document, refuses a file
// that is not 0600, owned by another uid or a symlink, and refuses a feed older than the one held. The file is read
// again only when it changed, so a decision costs one stat. When the feed is missing, unreadable, unverifiable or older
// the feed is closed: Current says false and the guard reaches no named person and allows no calls.
type PolicyFeed struct {
	path   string
	now    func() time.Time
	logger *slog.Logger
	mu     sync.Mutex
	held   *policyfeed.Verified
	open   bool
	seen   fingerprint
	retry  time.Time
	missed bool
}

type fingerprint struct {
	modified time.Time
	size     int64
	mode     os.FileMode
}

// NewPolicyFeed reads the feed setting. Unset gives none and no error.
func NewPolicyFeed(in Inputs) *PolicyFeed {
	path := in.Env(PolicyFeedPath)
	if path == "" {
		return nil
	}
	logger := in.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &PolicyFeed{path: filepath.Clean(path), now: in.Now, logger: logger}
}

// Current is the verified feed now, false when the feed is closed. A nil feed is closed.
func (f *PolicyFeed) Current() (policyfeed.Verified, bool) {
	if f == nil {
		return policyfeed.Verified{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refresh()
	if !f.open {
		return policyfeed.Verified{}, false
	}
	return *f.held, true
}

// refresh reads the file again when it changed, or when a refused one is due its retry.
func (f *PolicyFeed) refresh() {
	now := f.now()
	info, err := os.Lstat(f.path) //nolint:gosec // the path is the operator's own BAORI_POLICY_FEED setting
	if err != nil {
		f.closeWith("the policy feed is missing or unreadable, so the guard reaches no named person and allows no "+
			"calls", err)
		return
	}
	stamp := fingerprint{modified: info.ModTime(), size: info.Size(), mode: info.Mode()}
	if stamp == f.seen && (f.open || now.Before(f.retry)) {
		return
	}
	verified, ok := policyfeed.Load(f.path, f.held, f.now)
	f.seen = stamp
	if !ok {
		f.open, f.retry = false, now.Add(retryRefused)
		return
	}
	f.held, f.open, f.retry, f.missed = &verified, true, time.Time{}, false
}

// closeWith closes the feed and says so once, until it opens again.
func (f *PolicyFeed) closeWith(message string, err error) {
	if !f.missed {
		f.logger.Warn(message, slog.Any("error", err))
	}
	f.open, f.seen, f.missed = false, fingerprint{}, true
}
