package embedded_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func TestAC15InspectShowsTheVersionOfAHealthyFileWhileAGuardHoldsIt(t *testing.T) {
	path := pathIn(t)
	if got := embedded.Inspect(context.Background(), path); !got.OK || got.Version != 0 ||
		!strings.Contains(got.Reason, "not created yet") {
		t.Fatalf("a missing file shows %+v", got)
	}
	s := open(t, path)
	defer func() { _ = s.Close() }()
	if got := embedded.Inspect(context.Background(), path); !got.OK || got.Version != s.Current() ||
		got.Current != s.Current() {
		t.Fatalf("a healthy file shows %+v", got)
	}
}

func TestAC15InspectShowsAFileAheadNotWritableOrCorruptWithItsReason(t *testing.T) {
	path := pathIn(t)
	newer, err := embedded.OpenAhead(context.Background(), path)
	if err != nil {
		t.Fatalf("ahead: %v", err)
	}
	_ = newer.Close()
	if got := embedded.Inspect(context.Background(), path); got.OK || !strings.Contains(got.Reason, "newer guard") {
		t.Fatalf("a file ahead shows %+v", got)
	}
	if err := os.WriteFile(path, []byte("not a database at all, just some text bytes"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := embedded.Inspect(context.Background(), path); got.OK || got.Reason == "" {
		t.Fatalf("a corrupt file shows %+v", got)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if got := embedded.Inspect(context.Background(), path); got.OK || !strings.Contains(got.Reason, "not writable") {
		t.Fatalf("a read-only file shows %+v", got)
	}
}
