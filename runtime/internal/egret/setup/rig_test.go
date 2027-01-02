package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// theKey is the owner's enrolment proof key and otherKey a key of another server: 64 lowercase hex characters each.
const publicAddr = "0.0.0.0:8444"

// The keys are built from 16-character blocks so no 64-character literal sits in the source.
const (
	keyBlock   = "8c1f0e3b5a7d9c2e"
	otherBlock = "1111111111111111"
	theKey     = keyBlock + keyBlock + keyBlock + keyBlock
	otherKey   = otherBlock + otherBlock + otherBlock + otherBlock
)

// digestOf is the setting value for a key: sha256 of its 64 characters as text, as lowercase hex.
func digestOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// lockedLog is a log the page and its waiting line may write from two goroutines.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// stepClock is a clock moved by the test: Now is set by hand, and Sleep says it started and then waits for a tick or
// the end of its context, never the wall clock.
type stepClock struct {
	mu     sync.Mutex
	now    time.Time
	asleep chan time.Duration
	tick   chan struct{}
}

func newStepClock() *stepClock {
	return &stepClock{now: time.Unix(1_800_000_000, 0), asleep: make(chan time.Duration), tick: make(chan struct{})}
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *stepClock) Sleep(ctx context.Context, d time.Duration) error {
	select {
	case c.asleep <- d:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-c.tick:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// rig is one set-up page over a connector folder and state store.
type rig struct {
	page  *Page
	dir   string
	log   *lockedLog
	clock *stepClock
	store egret.Store
	env   map[string]string
}

func envWith(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func baseEnv() map[string]string {
	return map[string]string{DigestSetting: digestOf(theKey), PublicAddrSetting: publicAddr}
}

func open(t *testing.T, env map[string]string, dir string, store egret.Store) (*rig, error) {
	t.Helper()
	r := &rig{dir: dir, log: &lockedLog{}, clock: newStepClock(), store: store, env: env}
	page, err := FromEnv(Options{Env: envWith(env), Dir: dir, Store: store, Clock: r.clock, Log: r.log})
	r.page = page
	return r, err
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r, err := open(t, baseEnv(), t.TempDir(), &egret.MemoryStore{})
	if err != nil || r.page == nil {
		t.Fatalf("the set-up page did not open: %v", err)
	}
	return r
}

// brokenStore is a connector state store that cannot be read.
type brokenStore struct{}

func (brokenStore) Load() (egret.State, error) { return egret.State{}, errors.New("unreadable") }
func (brokenStore) Save(egret.State) error     { return nil }

// answer is one page answer.
type answer struct {
	status int
	body   string
	header http.Header
}

func (r *rig) get() answer {
	return r.serve(httptest.NewRequestWithContext(context.Background(), http.MethodGet, Path, http.NoBody))
}

func (r *rig) post(from, key string) answer {
	form := strings.NewReader(url.Values{"key": {key}}.Encode())
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, Path, form)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.RemoteAddr = from
	return r.serve(request)
}

func (r *rig) serve(request *http.Request) answer {
	recorder := httptest.NewRecorder()
	r.page.ServeHTTP(recorder, request)
	return answer{status: recorder.Code, body: recorder.Body.String(), header: recorder.Header()}
}

func (r *rig) heldPath() string { return filepath.Join(r.dir, heldFile) }

// codeOf is the data-code of the page's one coded paragraph.
func codeOf(body string) string {
	found := regexp.MustCompile(`data-code="([a-z-]+)"`).FindStringSubmatch(body)
	if found == nil {
		return ""
	}
	return found[1]
}

// leaks reports whether text holds any 8-character run of the key or of its digest.
func leaks(text, key string) bool {
	for _, secret := range []string{key, digestOf(key)} {
		for i := 0; i+8 <= len(secret); i++ {
			if strings.Contains(text, secret[i:i+8]) {
				return true
			}
		}
	}
	return false
}
