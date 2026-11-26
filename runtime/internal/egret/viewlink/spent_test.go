package viewlink

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// @obligation UE-29
// TestUE29SpentLinksAreKeptOnDiskUntilTheyExpire proves a spent nonce is kept as a hash in a 0600 file, refused again
// until its time, forgotten after it, and read back after a restart.
func TestUE29SpentLinksAreKeptOnDiskUntilTheyExpire(t *testing.T) {
	at := begin()
	now := func() time.Time { return at }
	path := filepath.Join(t.TempDir(), "view-links.json")
	spent, err := OpenSpent(path, now)
	failIf(t, err != nil, "opening: %v", err)
	fresh, err := spent.Spend("nonce-one-0000000000000000", begin().Add(time.Minute))
	failIf(t, err != nil || !fresh, "got %v %v, want the first spend fresh", fresh, err)
	fresh, _ = spent.Spend("nonce-two-0000000000000000", begin().Add(2*time.Minute))
	failIf(t, !fresh, "got a second nonce spent, want it fresh")
	info, err := os.Stat(path)
	failIf(t, err != nil || info.Mode().Perm() != spentMode, "got %v %v, want mode 0600", info, err)
	raw, _ := os.ReadFile(path) //nolint:gosec // the test's own temp file
	failIf(t, strings.Contains(string(raw), "nonce-one"), "got %s, want hashes, never a nonce", raw)
	again, err := OpenSpent(path, now)
	failIf(t, err != nil, "reopening: %v", err)
	fresh, _ = again.Spend("nonce-one-0000000000000000", begin().Add(time.Minute))
	failIf(t, fresh, "got a spent nonce fresh after a restart, want it used")
	at = begin().Add(time.Minute + time.Second)
	fresh, _ = again.Spend("nonce-one-0000000000000000", at.Add(time.Minute))
	failIf(t, !fresh, "got a nonce past its time used, want it forgotten and fresh")
	fresh, _ = again.Spend("nonce-two-0000000000000000", at.Add(time.Minute))
	failIf(t, fresh, "got a nonce still in its time fresh, want it used")
}

// @obligation UE-29
// TestUE29SpentLinksThatDoNotReadRefuseToOpen proves a damaged or unreadable spent-links file refuses to open, so a
// used link never works again, and a file that cannot be replaced fails the spend.
func TestUE29SpentLinksThatDoNotReadRefuseToOpen(t *testing.T) {
	dir := t.TempDir()
	now := begin
	damaged := filepath.Join(dir, "damaged.json")
	failIf(t, os.WriteFile(damaged, []byte("{"), spentMode) != nil, "writing")
	_, err := OpenSpent(damaged, now)
	failIf(t, err == nil, "got a damaged file open, want a refusal")
	_, err = OpenSpent(dir, now)
	failIf(t, err == nil, "got a folder open as the file, want a refusal")
	busy := filepath.Join(dir, "busy")
	failIf(t, os.MkdirAll(filepath.Join(busy, "inside"), 0o700) != nil, "making a folder")
	spent := &SpentLinks{path: busy, now: now, held: map[string]time.Time{}}
	_, err = spent.Spend("nonce-three-00000000000000", begin().Add(time.Minute))
	failIf(t, err == nil, "got a spend over a folder, want an error")
	_, statErr := os.Stat(busy + ".tmp")
	failIf(t, statErr == nil, "got the temp file left behind, want it removed")
}
