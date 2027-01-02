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
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// @obligation AC-10
// TestAC10TheFormOpensAndTheWaitEndsWithTheMatchingKey proves a digest install serves the form, the connector's wait
// gives nothing until a key whose sha256 matches is posted, and then gives exactly that key.
func TestAC10TheFormOpensAndTheWaitEndsWithTheMatchingKey(t *testing.T) {
	r := newRig(t)
	if got := r.get(); got.status != http.StatusOK || !strings.Contains(got.body, `<form class="setup"`) {
		t.Fatalf("the form was not served: %d %s", got.status, got.body)
	}
	wait := r.page.ProofKey()
	if wait == nil {
		t.Fatalf("an open page gave no wait")
	}
	type result struct {
		key []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		key, err := wait(t.Context())
		done <- result{key, err}
	}()
	<-r.clock.asleep
	if got := r.post("192.0.2.1:5000", otherKey); codeOf(got.body) != CodeMismatch {
		t.Fatalf("a key of another server was taken: %s", got.body)
	}
	select {
	case <-done:
		t.Fatalf("the wait ended on a key that does not match")
	default:
	}
	if got := r.post("192.0.2.1:5000", theKey); got.status != http.StatusOK || codeOf(got.body) != CodeAccepted {
		t.Fatalf("the matching key was not accepted: %d %s", got.status, got.body)
	}
	if got := <-done; got.err != nil || string(got.key) != theKey {
		t.Fatalf("the wait gave %q, %v", got.key, got.err)
	}
}

// @obligation AC-11
// TestAC11AWrongKeyIsRefusedCountedAndNeverEchoed proves a key whose sha256 differs is setup-secret-mismatch with
// nothing stored, counts against the per-caller limit and the whole page per-minute cap, tries past either are
// setup-rate-limited with when to try again, the right key is still taken while both limits are used up, and no answer
// or log line holds any part of the pasted key or the digest.
//
//nolint:gocyclo,gocognit // one scenario, read top to bottom
func TestAC11AWrongKeyIsRefusedCountedAndNeverEchoed(t *testing.T) {
	r := newRig(t)
	var said strings.Builder
	for range PerCaller {
		got := r.post("192.0.2.7:1", otherKey)
		said.WriteString(got.body)
		if got.status != http.StatusForbidden || codeOf(got.body) != CodeMismatch {
			t.Fatalf("a wrong key gave %d %s", got.status, codeOf(got.body))
		}
	}
	if _, err := os.Stat(r.heldPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a wrong key was stored: %v", err)
	}
	limited := r.post("192.0.2.7:2", otherKey)
	if limited.status != http.StatusTooManyRequests || codeOf(limited.body) != CodeRateLimited ||
		limited.header.Get("Retry-After") != "60" {
		t.Fatalf("a caller past its limit was not rate limited: %d %s", limited.status, limited.body)
	}
	r.clock.add(time.Minute)
	if got := r.post("192.0.2.7:3", otherKey); codeOf(got.body) != CodeMismatch {
		t.Fatalf("the caller's limit did not end after a minute: %s", codeOf(got.body))
	}
	for i := 1; i < PerPage; i++ {
		said.WriteString(r.post("198.51.100."+strconv.Itoa(i)+":1", otherKey).body)
	}
	if got := r.post("203.0.113.9:1", otherKey); codeOf(got.body) != CodeRateLimited {
		t.Fatalf("a caller past the whole page cap was not rate limited: %s", codeOf(got.body))
	}
	if got := r.post("[2001:db8::1]:1", otherKey); codeOf(got.body) != CodeRateLimited {
		t.Fatalf("an IPv6 caller past the whole page cap was not rate limited: %s", codeOf(got.body))
	}
	if got := r.post("203.0.113.9:1", theKey); got.status != http.StatusOK || codeOf(got.body) != CodeAccepted {
		t.Fatalf("the right key was refused while the limits were used up: %d %s", got.status, codeOf(got.body))
	}
	if leaks(said.String()+limited.body+r.log.String(), otherKey) || leaks(said.String()+r.log.String(), theKey) {
		t.Fatalf("an answer or the log holds part of the pasted key or the digest")
	}
	if strings.Contains(said.String(), `value=`) {
		t.Fatalf("the input was rendered with a value")
	}
}

// @obligation AC-12
// TestAC12TwoCorrectKeysAtOnceHoldExactlyOne proves two correct keys posted at the same moment hold exactly one key,
// 0600, through a temp file renamed into place with none left over; the other post and a later one get setup-closed,
// and the held file is unchanged.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC12TwoCorrectKeysAtOnceHoldExactlyOne(t *testing.T) {
	r := newRig(t)
	start := make(chan struct{})
	froms := []string{"192.0.2.1:1", "192.0.2.2:1"}
	answers := make(chan answer, len(froms))
	var both sync.WaitGroup
	for _, from := range froms {
		both.Go(func() {
			<-start
			answers <- r.post(from, "  "+theKey+"\n")
		})
	}
	close(start)
	both.Wait()
	close(answers)
	codes := map[string]int{}
	for got := range answers {
		codes[codeOf(got.body)]++
	}
	if codes[CodeAccepted] != 1 || codes[CodeClosed] != 1 {
		t.Fatalf("two correct keys at once gave %v", codes)
	}
	info, err := os.Stat(r.heldPath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the held key is not one file with mode 0600: %v %v", info, err)
	}
	before, _ := os.ReadFile(r.heldPath())
	if later := r.post("192.0.2.3:1", theKey); later.status != http.StatusConflict || codeOf(later.body) != CodeClosed {
		t.Fatalf("a later matching post gave %d %s", later.status, codeOf(later.body))
	}
	after, _ := os.ReadFile(r.heldPath())
	entries, _ := os.ReadDir(r.dir)
	if string(before) != theKey || !bytes.Equal(before, after) || len(entries) != 1 {
		t.Fatalf("the held key changed or a temp file was left: %d entries", len(entries))
	}
	if err := r.page.held.hold([]byte(theKey), func() {}); !errors.Is(err, errHeld) {
		t.Fatalf("a second hold was not refused: %v", err)
	}
}

// @obligation AC-12
// TestAC12AHeldFileFromElsewhereIsNeverReplaced proves a key file that appeared after start is never replaced, and a
// folder the key cannot be written to answers setup-not-held, logs only the folder, and keeps the form open.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC12AHeldFileFromElsewhereIsNeverReplaced(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(r.heldPath(), []byte(theKey), 0o600); err != nil {
		t.Fatalf("writing the file: %v", err)
	}
	if err := r.page.held.hold([]byte(theKey), func() {}); !errors.Is(err, errHeld) {
		t.Fatalf("a held file was replaced: %v", err)
	}
	locked := newRig(t)
	if err := os.Chmod(locked.dir, 0o500); err != nil { //nolint:gosec // a folder the key cannot be written to
		t.Fatalf("locking the folder: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked.dir, 0o700) }) //nolint:gosec // the folder made writable again
	got := locked.post("192.0.2.1:1", theKey)
	if got.status != http.StatusInternalServerError || codeOf(got.body) != CodeNotHeld ||
		!strings.Contains(got.body, `<form class="setup"`) || leaks(locked.log.String()+got.body, theKey) {
		t.Fatalf("a folder that cannot be written gave %d %s", got.status, got.body)
	}
	if err := writeOnce(filepath.Join(t.TempDir(), "absent", heldFile), []byte(theKey)); err == nil {
		t.Fatalf("a key was written into a missing folder")
	}
	unreadable := filepath.Join(t.TempDir(), "unreadable")
	if err := os.MkdirAll(filepath.Join(unreadable, heldFile), 0o700); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	if _, err := openHeld(unreadable, [sha256.Size]byte{}); err == nil {
		t.Fatalf("a held key that cannot be read was used")
	}
	if err := os.WriteFile(filepath.Join(unreadable, heldFile, "x"), nil, 0o600); err != nil {
		t.Fatalf("filling the folder: %v", err)
	}
	gone := &Held{path: filepath.Join(unreadable, "gone")}
	if err := (&Held{path: filepath.Join(unreadable, heldFile)}).remove(); err == nil || gone.remove() != nil {
		t.Fatalf("removing the held key did not report a folder in the way: %v", err)
	}
	sealed := &Held{path: filepath.Join(locked.dir, heldFile)}
	if err := os.Chmod(locked.dir, 0o000); err != nil {
		t.Fatalf("sealing the folder: %v", err)
	}
	if err := sealed.hold([]byte(theKey), func() {}); err == nil || errors.Is(err, errHeld) {
		t.Fatalf("a folder that cannot be read was taken as held: %v", err)
	}
}

// @obligation AC-13
// TestAC13NoDigestNoPageAndEnrolledIsClosed proves no digest gives no page, no wait and the enrol request unwrapped; a
// digest with no public address stops the start naming it; and an enrolled connector's page answers setup-closed for
// its whole life, with no wait and the held key file removed.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC13NoDigestNoPageAndEnrolledIsClosed(t *testing.T) {
	none, err := open(t, map[string]string{KeySetting: theKey}, t.TempDir(), nil)
	if err != nil || none.page != nil || none.page.ProofKey() != nil {
		t.Fatalf("no digest still made a page: %v", err)
	}
	enrol := func(context.Context, *http.Client, egret.EnrolRequest) error { return nil }
	if none.page.Enrol(enrol) == nil {
		t.Fatalf("no digest dropped the enrol request")
	}
	noAddr := baseEnv()
	delete(noAddr, PublicAddrSetting)
	if _, err := open(t, noAddr, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), PublicAddrSetting) {
		t.Fatalf("a digest with no public address was not stopped by name: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, heldFile), []byte(theKey), 0o600); err != nil {
		t.Fatalf("writing the held key: %v", err)
	}
	store := &egret.MemoryStore{}
	_ = store.Save(egret.State{Enrolled: true})
	enrolled, err := open(t, baseEnv(), dir, store)
	if err != nil || enrolled.page.ProofKey() != nil {
		t.Fatalf("an enrolled connector waits for a key: %v", err)
	}
	if _, err := os.Stat(enrolled.heldPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an enrolled connector kept the held key: %v", err)
	}
	for _, got := range []answer{enrolled.get(), enrolled.post("192.0.2.1:1", theKey), enrolled.get()} {
		if codeOf(got.body) != CodeClosed || strings.Contains(got.body, "<form") {
			t.Fatalf("an enrolled connector's page was not closed: %s", got.body)
		}
	}
	if enrolled.page.Enrol(enrol) == nil {
		t.Fatalf("a closed page dropped the enrol request")
	}
	if _, err := open(t, baseEnv(), t.TempDir(), brokenStore{}); err == nil {
		t.Fatalf("a state store that cannot be read was taken as not enrolled")
	}
}

// @obligation AC-14
// TestAC14ABadDigestOrTwoKeysStopTheStart proves a digest that is not 64 lowercase hex characters, or a settings key
// whose sha256 differs, stops the start with one named sentence that holds neither value, and a matching settings key
// is used with the page closed.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC14ABadDigestOrTwoKeysStopTheStart(t *testing.T) {
	for _, bad := range []string{
		strings.ToUpper(digestOf(theKey)), digestOf(theKey)[:63], digestOf(theKey) + "0", "  ",
		strings.Repeat("g", 64), "sha256:" + digestOf(theKey),
	} {
		env := baseEnv()
		env[DigestSetting] = bad
		_, err := open(t, env, t.TempDir(), nil)
		if err == nil || !strings.Contains(err.Error(), DigestSetting) || strings.Count(err.Error(), ".") > 1 ||
			(strings.TrimSpace(bad) != "" && strings.Contains(err.Error(), strings.TrimSpace(bad))) {
			t.Fatalf("a digest of %q gave %v", bad, err)
		}
	}
	env := baseEnv()
	env[KeySetting] = otherKey
	_, err := open(t, env, t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), KeySetting) || !strings.Contains(err.Error(), DigestSetting) ||
		leaks(err.Error(), otherKey) || leaks(err.Error(), theKey) {
		t.Fatalf("two keys that differ gave %v", err)
	}
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte(theKey+"\n"), 0o600); err != nil {
		t.Fatalf("writing the key file: %v", err)
	}
	matching := baseEnv()
	matching[KeySetting+"_FILE"] = file
	matching[DigestSetting] = "  " + digestOf(theKey) + "\n"
	r, err := open(t, matching, t.TempDir(), nil)
	if err != nil || r.page.ProofKey() != nil || codeOf(r.get().body) != CodeClosed {
		t.Fatalf("a matching settings key did not close the page: %v", err)
	}
}

// @obligation AC-15
// TestAC15APasteIsTrimmedAndAMalformedOneCounts proves a key with spaces or newlines around it is trimmed and taken,
// and a trimmed value that is not exactly 64 lowercase hex characters, an empty post among them, is
// setup-key-malformed with its fix sentence and counts against the limits.
func TestAC15APasteIsTrimmedAndAMalformedOneCounts(t *testing.T) {
	r := newRig(t)
	malformed := []string{"", "   \n", theKey[:63], theKey + "0", strings.ToUpper(theKey), theKey[:32] + " " + theKey[32:]}
	for _, value := range malformed[:PerCaller] {
		got := r.post("192.0.2.5:1", value)
		if got.status != http.StatusBadRequest || codeOf(got.body) != CodeMalformed ||
			!strings.Contains(got.body, MalformedSentence) {
			t.Fatalf("%q gave %d %s", value, got.status, codeOf(got.body))
		}
	}
	if got := r.post("192.0.2.5:1", otherKey); codeOf(got.body) != CodeRateLimited {
		t.Fatalf("malformed tries were not counted: %s", codeOf(got.body))
	}
	if got := r.post("192.0.2.6:1", malformed[5]); codeOf(got.body) != CodeMalformed {
		t.Fatalf("a key split by a space was taken: %s", codeOf(got.body))
	}
	broken := httptest.NewRequestWithContext(context.Background(), http.MethodPost, Path, strings.NewReader("key=%zz"))
	broken.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	broken.RemoteAddr = "192.0.2.8:1"
	if got := r.serve(broken); codeOf(got.body) != CodeMalformed {
		t.Fatalf("a body that is not a form was taken: %s", codeOf(got.body))
	}
	if got := r.post("192.0.2.9:1", " \t"+theKey+"\r\n "); codeOf(got.body) != CodeAccepted {
		t.Fatalf("a key with spaces around it was not trimmed: %s", codeOf(got.body))
	}
	if held, _ := os.ReadFile(r.heldPath()); string(held) != theKey {
		t.Fatalf("the trimmed key was not the one held")
	}
}

// @obligation AC-16
// TestAC16TheFormIsOnePlainFormAndTheCopyIsPinned proves the form is one plain HTML POST with no script, one labelled
// password input that is never given a value, and one submit button, and pins each state's sentence with its role.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC16TheFormIsOnePlainFormAndTheCopyIsPinned(t *testing.T) {
	r := newRig(t)
	form := r.get().body
	input := regexp.MustCompile(`<input [^>]*>`).FindAllString(form, -1)
	if len(input) != 1 || strings.Count(form, "<form") != 1 || strings.Count(form, "<button") != 1 ||
		strings.Contains(form, "<script") || !strings.Contains(form, `method="post"`) {
		t.Fatalf("the form is not one plain post with one input and one button: %s", form)
	}
	for _, attribute := range []string{
		`id="setup-key"`, `type="password"`, `autocomplete="off"`, `spellcheck="false"`, "autofocus",
	} {
		if !strings.Contains(input[0], attribute) {
			t.Fatalf("the input lacks %s: %s", attribute, input[0])
		}
	}
	if !strings.Contains(form, `<label class="field-label" for="setup-key">Enrolment key</label>`) ||
		!strings.Contains(form, `<button class="submit" type="submit">`) || strings.Contains(input[0], "value") {
		t.Fatalf("the input has no visible label, the button is not a submit, or the input has a value: %s", form)
	}
	pinned := map[string][2]string{
		CodeMismatch: {
			roleAlert, "This is not the key for this server. Paste the enrolment key Egret showed you when you started the " +
				"set-up.",
		},
		CodeMalformed:   {roleAlert, "The key is 64 letters and digits. Paste the whole key again."},
		CodeRateLimited: {roleAlert, "Too many tries. Wait a minute, then try again."},
	}
	posts := map[string]string{CodeMismatch: otherKey, CodeMalformed: "short"}
	for code, value := range posts {
		got := r.post("192.0.2.1:1", value)
		expectCopy(t, got.body, code, pinned[code])
		if strings.Contains(got.body, "value=") || !strings.Contains(got.body, `<form class="setup"`) {
			t.Fatalf("after %s the form is gone or the input has a value", code)
		}
	}
	for range PerCaller {
		r.post("192.0.2.2:1", "short")
	}
	expectCopy(t, r.post("192.0.2.2:1", "short").body, CodeRateLimited, pinned[CodeRateLimited])
	accepted := r.post("192.0.2.3:1", theKey).body
	expectCopy(t, accepted, CodeAccepted, [2]string{roleStatus, "The key is held and the connector is enrolling " +
		"now. You can close this window. See the result of enrolment on the Egret dashboard or in the connector log."})
	expectCopy(t, r.post("192.0.2.4:1", theKey).body, CodeClosed, [2]string{roleStatus, "This server already has its " +
		"key or is enrolled. Nothing more to do here. This server holds its key and is enrolling now. See the result " +
		"of enrolment on the Egret dashboard or in the connector log."})
	if strings.Contains(accepted, "<form") {
		t.Fatalf("the accepted page still shows the form")
	}
}

// expectCopy checks a page carries the code with its role and its exact sentence.
func expectCopy(t *testing.T, body, code string, pinned [2]string) {
	t.Helper()
	role, sentence := pinned[0], pinned[1]
	shown := regexp.MustCompile(`role="` + role + `"[^>]*data-code="` + code + `">([^<]*)<`).FindStringSubmatch(body)
	if shown == nil || strings.ReplaceAll(shown[1], "&#39;", "'") != sentence {
		t.Fatalf("%s is not shown with role %s and its sentence: %s", code, role, body)
	}
}

// @obligation AC-17
// TestAC17AHeldKeyIsReusedOnRestart proves a key held before a restart is used again with no form and the page shows
// the held state, enrolling or enrol-code-expired with its fix, and a restart before any paste serves the form again;
// a held file that is not this digest's key stops the start.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC17AHeldKeyIsReusedOnRestart(t *testing.T) {
	first := newRig(t)
	if got := first.post("192.0.2.1:1", theKey); codeOf(got.body) != CodeAccepted {
		t.Fatalf("the key was not held: %s", codeOf(got.body))
	}
	again, err := open(t, baseEnv(), first.dir, first.store)
	if err != nil {
		t.Fatalf("restarting with a held key: %v", err)
	}
	key, err := again.page.ProofKey()(t.Context())
	if err != nil || string(key) != theKey || again.log.String() != "" {
		t.Fatalf("the held key was not used again at once: %q %v %q", key, err, again.log.String())
	}
	expectCopy(t, again.get().body, CodeEnrolling, [2]string{roleStatus, EnrollingSentence})
	if strings.Contains(again.get().body, "<form") {
		t.Fatalf("a restart with a held key served the form")
	}
	ctx, cancel := context.WithCancel(t.Context())
	expired := again.page.Enrol(func(context.Context, *http.Client, egret.EnrolRequest) error {
		return egret.ErrCodeExpired
	})
	done := make(chan error, 1)
	go func() { done <- expired(ctx, nil, egret.EnrolRequest{}) }()
	for codeOf(again.get().body) != egret.ErrCodeExpired.Code {
		select {
		case err := <-done:
			t.Fatalf("an expired enrol code stopped at once: %v", err)
		default:
		}
	}
	expectCopy(t, again.get().body, egret.ErrCodeExpired.Code, [2]string{roleAlert, "Get a new enrol code from " +
		"Egret, put it in this server's enrol code setting and restart the server. Your key is kept."})
	cancel()
	if err := <-done; !errors.Is(err, egret.ErrCodeExpired) {
		t.Fatalf("a stopped connector did not end with the expired code: %v", err)
	}
	fresh, _ := open(t, baseEnv(), t.TempDir(), nil)
	if !strings.Contains(fresh.get().body, `<form class="setup"`) {
		t.Fatalf("a restart before any paste did not serve the form")
	}
	if err := os.WriteFile(fresh.heldPath(), []byte(otherKey), 0o600); err != nil {
		t.Fatalf("writing the file: %v", err)
	}
	if _, err := open(t, baseEnv(), fresh.dir, nil); err == nil || leaks(err.Error(), otherKey) {
		t.Fatalf("a held key of another digest was used: %v", err)
	}
}

// @obligation AC-18
// TestAC18TheHeldKeyIsDeletedOnlyOnceEnrolmentIsSaved proves an enrolment that fails keeps the held key file for the
// next start, an enrolment Egret accepts keeps it too until the enrolled state is saved, so a failed save keeps it,
// and only Enrolled, run after the save, deletes it and closes the page.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC18TheHeldKeyIsDeletedOnlyOnceEnrolmentIsSaved(t *testing.T) {
	r := newRig(t)
	if got := r.post("192.0.2.1:1", theKey); codeOf(got.body) != CodeAccepted {
		t.Fatalf("the key was not held: %s", codeOf(got.body))
	}
	used := r.page.Enrol(func(context.Context, *http.Client, egret.EnrolRequest) error { return egret.ErrCodeUsed })
	if err := used(t.Context(), nil, egret.EnrolRequest{}); !errors.Is(err, egret.ErrCodeUsed) {
		t.Fatalf("a refused enrolment gave %v", err)
	}
	if _, err := os.Stat(r.heldPath()); err != nil {
		t.Fatalf("a failed enrolment removed the held key: %v", err)
	}
	enrolled := r.page.Enrol(func(context.Context, *http.Client, egret.EnrolRequest) error { return nil })
	if err := enrolled(t.Context(), nil, egret.EnrolRequest{}); err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	if _, err := os.Stat(r.heldPath()); err != nil {
		t.Fatalf("an accepted enrolment removed the held key before its state was saved: %v", err)
	}
	saved := r.page.Enrolled()
	if saved == nil {
		t.Fatalf("an open page gave no enrolled hook")
	}
	saved()
	if _, err := os.Stat(r.heldPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a saved enrolment kept the held key: %v", err)
	}
	if got := r.get(); codeOf(got.body) != CodeClosed || r.page.Enrolled() != nil {
		t.Fatalf("the page did not close after enrolment: %s", codeOf(got.body))
	}
	stuck := newRig(t)
	stuck.post("192.0.2.1:1", theKey)
	if err := os.Remove(stuck.heldPath()); err != nil || os.Mkdir(stuck.heldPath(), 0o700) != nil {
		t.Fatalf("putting a folder in the key's place: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stuck.heldPath(), "x"), nil, 0o600); err != nil {
		t.Fatalf("filling the folder: %v", err)
	}
	stuck.page.Enrolled()()
	if !strings.Contains(stuck.log.String(), "could not be removed") {
		t.Fatalf("a key file that could not be removed was not logged: %s", stuck.log.String())
	}
}

// @obligation AC-19
// TestAC19TheWaitLogsItsLineEveryHourAndNeverStops proves the wait logs one line naming the set-up address at start
// and after each further hour, never the key or the digest, does not stop on its own, ends only with its context, and
// each try is logged by caller and time only.
func TestAC19TheWaitLogsItsLineEveryHourAndNeverStops(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := r.page.ProofKey()(ctx)
		done <- err
	}()
	line := "connector: waiting for the enrolment key on " + Path + " at this server's public address; open it and " +
		"paste the key once\n"
	for hours := 1; hours <= 3; hours++ {
		if slept := <-r.clock.asleep; slept != WaitEvery {
			t.Fatalf("the wait slept %s, want an hour", slept)
		}
		if got := strings.Count(r.log.String(), line); got != hours {
			t.Fatalf("after %d hours the waiting line was logged %d times: %q", hours-1, got, r.log.String())
		}
		select {
		case err := <-done:
			t.Fatalf("the wait stopped on its own: %v", err)
		default:
		}
		r.clock.tick <- struct{}{}
	}
	<-r.clock.asleep
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("a stopped wait gave %v", err)
	}
	r.post("192.0.2.44:5555", otherKey)
	attempt := "connector: 1 refused set-up attempts since the last count, the last from 192.0.2.44 at " +
		r.clock.Now().UTC().Format(time.RFC3339) + "\n"
	if !strings.HasSuffix(r.log.String(), attempt) || leaks(r.log.String(), otherKey) ||
		leaks(r.log.String(), theKey) {
		t.Fatalf("the try was not logged by caller and time only: %q", r.log.String())
	}
}

// @obligation AC-16
// TestAC16TheShellStylesTheFieldAndTheButtonAt320px proves the shell stylesheet gives the set-up page's field and
// submit button token colours, a full width that fits a 320px screen, a 44px touch height and visible keyboard focus.
func TestAC16TheShellStylesTheFieldAndTheButtonAt320px(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "pages", "page.css"))
	if err != nil {
		t.Fatalf("reading the shell stylesheet: %v", err)
	}
	css := string(raw)
	rule := func(selector string) string {
		_, after, _ := strings.Cut(css, "\n"+selector+" {")
		block, _, _ := strings.Cut(after, "}")
		return block
	}
	const touchHeight = "min-height: calc(var(--space-7) - var(--space-1))"
	for selector, wants := range map[string][]string{
		".field": {
			"width: 100%", "min-width: 0", touchHeight, "solid var(--color-control)", "var(--color-text)",
			"var(--color-surface)",
		},
		".submit":      {"width: 100%", touchHeight, "var(--color-accent)", "var(--color-on-accent)"},
		".field-label": {"display: block"},
	} {
		block := rule(selector)
		for _, want := range wants {
			if !strings.Contains(block, want) {
				t.Fatalf("%s lacks %q: %s", selector, want, block)
			}
		}
	}
	if !strings.Contains(css, ".field:focus-visible,\n.submit:focus-visible {\n  outline: var(--focus-width") {
		t.Fatalf("the field and the button show no keyboard focus")
	}
	if !strings.Contains(newRig(t).get().body, `class="page page-full"`) {
		t.Fatalf("the set-up page is not in the full layout")
	}
}

// @obligation AC-19
// TestAC19TheWaitingLineLinksTheOriginAndRefusalsAreCountedAMinute proves the waiting line links the page on
// BAORI_CONNECTOR_ORIGIN when it is set, and a flood of refused posts writes one counted line a minute, never a line
// per post, while the post that holds the key is logged by caller and time.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC19TheWaitingLineLinksTheOriginAndRefusalsAreCountedAMinute(t *testing.T) {
	env := baseEnv()
	env[OriginSetting] = "https://server.example:8443/"
	r, err := open(t, env, t.TempDir(), &egret.MemoryStore{})
	if err != nil {
		t.Fatalf("the set-up page did not open: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() { _, _ = r.page.ProofKey()(ctx) }()
	<-r.clock.asleep
	cancel()
	if !strings.Contains(r.log.String(), "waiting for the enrolment key on https://server.example:8443"+Path+";") {
		t.Fatalf("the waiting line does not link the origin: %q", r.log.String())
	}
	for i := range 3 * PerPage {
		r.post("198.51.100."+strconv.Itoa(i%200)+":1", otherKey)
	}
	if got := strings.Count(r.log.String(), "refused set-up attempts"); got != 1 {
		t.Fatalf("a flood of refused posts wrote %d count lines, want 1: %q", got, r.log.String())
	}
	r.clock.add(time.Minute)
	r.post("192.0.2.50:1", "short")
	if !strings.Contains(r.log.String(), "connector: "+strconv.Itoa(3*PerPage)+" refused set-up attempts since "+
		"the last count, the last from 192.0.2.50") {
		t.Fatalf("the next minute did not log the count: %q", r.log.String())
	}
	r.post("192.0.2.51:1", theKey)
	if !strings.Contains(r.log.String(), "connector: set-up attempt from 192.0.2.51 at ") ||
		leaks(r.log.String(), theKey) || leaks(r.log.String(), otherKey) {
		t.Fatalf("the post that held the key was not logged by caller and time only: %q", r.log.String())
	}
	fallback := Path + " at this server's public address"
	if linkOf("not a url %zz") != fallback || linkOf("http://plain.example") != fallback {
		t.Fatalf("a setting that is not an https origin was linked")
	}
}
