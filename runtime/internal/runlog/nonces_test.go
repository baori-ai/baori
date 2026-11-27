package runlog

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// @obligation AC-28 EF-17
// TestEF17AC28NonceIsSingleUseAcrossARestart proves a nonce kept in a file is refused again by a fresh holder, as after
// a restart, until its request is past usable, and a file that does not read refuses the read.
func TestEF17AC28NonceIsSingleUseAcrossARestart(t *testing.T) {
	clock := &moving{at: start}
	path := filepath.Join(t.TempDir(), "state", "run-log-nonces.json")
	first := &Nonces{Path: path, Now: clock.Now}
	if fresh, err := first.Take(nonceA, start.Add(time.Minute)); !fresh || err != nil {
		t.Fatalf("got %v, %v, want the first use taken", fresh, err)
	}
	restarted := &Nonces{Path: path, Now: clock.Now}
	if fresh, err := restarted.Take(nonceA, start.Add(time.Minute)); fresh || err != nil {
		t.Fatalf("got %v, %v, want a replay after the restart", fresh, err)
	}
	clock.set(start.Add(time.Minute + time.Second))
	if fresh, err := restarted.Take(nonceA, start.Add(3*time.Minute)); !fresh || err != nil {
		t.Fatalf("got %v, %v, want the nonce let go once past usable", fresh, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Nonces{Path: path, Now: clock.Now}).Take("other", start); err == nil {
		t.Fatal("want a nonces file that does not read refused")
	}
}
