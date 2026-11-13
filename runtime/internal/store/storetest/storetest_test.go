package storetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestTheMemoryStoreIsTheDefault(t *testing.T) {
	getenv = func(string) string { return "" }
	t.Cleanup(func() { getenv = osGetenv })
	if _, isMemory := Open(t).(*memory.Store); !isMemory {
		t.Fatal("no variable did not give the memory store")
	}
}

func TestTheVariableChoosesAFreshEmbeddedFile(t *testing.T) {
	getenv = func(name string) string {
		if name == Variable {
			return Embedded
		}
		return ""
	}
	t.Cleanup(func() { getenv = osGetenv })
	if _, isFile := Open(t).(*embedded.Store); !isFile {
		t.Fatal("the variable did not give the embedded store")
	}
}

// refusing is a test whose folder cannot hold the store, and whose Fatalf stops the call by panicking with the reason.
type refusing struct {
	testing.TB
	folder string
}

func (r refusing) TempDir() string { return r.folder }

func (refusing) Fatalf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }

func TestAStoreThatCannotOpenFailsTheTestWithTheReason(t *testing.T) {
	getenv = func(string) string { return Embedded }
	t.Cleanup(func() { getenv = osGetenv })
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	defer func() {
		if reason, _ := recover().(string); !strings.Contains(reason, "opening the embedded test store") {
			t.Fatalf("the failure said %q", reason)
		}
	}()
	Open(refusing{TB: t, folder: blocked})
}
