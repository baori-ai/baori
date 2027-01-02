package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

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
