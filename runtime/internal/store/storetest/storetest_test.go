package storetest

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestTheMemoryStoreIsTheDefault(t *testing.T) {
	t.Setenv(Variable, "")
	if _, isMemory := Open(t).(*memory.Store); !isMemory {
		t.Fatal("no variable did not give the memory store")
	}
}

func TestTheVariableChoosesAFreshEmbeddedFile(t *testing.T) {
	t.Setenv(Variable, Embedded)
	if _, isFile := Open(t).(*embedded.Store); !isFile {
		t.Fatal("the variable did not give the embedded store")
	}
}

// refusing is a test whose folder cannot hold the store, and whose Fatalf records the reason and stops the call.
type refusing struct {
	testing.TB
	folder string
	reason string
}

func (r *refusing) TempDir() string { return r.folder }

func (r *refusing) Fatalf(format string, args ...any) {
	r.reason = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func TestAStoreThatCannotOpenFailsTheTestWithTheReason(t *testing.T) {
	t.Setenv(Variable, Embedded)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	refused := &refusing{TB: t, folder: blocked}
	done := make(chan struct{})
	go func() {
		defer close(done)
		Open(refused)
	}()
	<-done
	if !strings.Contains(refused.reason, "opening the embedded test store") {
		t.Fatalf("the failure said %q", refused.reason)
	}
}
