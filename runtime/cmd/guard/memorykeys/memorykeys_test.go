package memorykeys

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
)

func digestOf(k memoryrules.Keys) []byte { return k.Digest }

func TestAStoreIsSealedUnderTheKeysItsMemoryKeyDerives(t *testing.T) {
	store, err := SealedUnder(&memorystep.Store{}, bytes.Repeat([]byte{1}, 32))
	if err != nil || len(store.Key) == 0 || store.Sealer == nil {
		t.Fatalf("got %+v, %v", store, err)
	}
	if _, err := SealedUnder(&memorystep.Store{}, nil); !errors.Is(err, memoryrules.ErrEmptyKey) {
		t.Fatalf("an empty memory key gave %v", err)
	}
}

func TestAPairIsTheLiveKeyAndThePreviousOne(t *testing.T) {
	live, previous := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	got, before, err := Pair(digestOf, live, previous, nil)
	if err != nil || len(got) == 0 || len(before) == 0 || bytes.Equal(got, before) {
		t.Fatalf("a live and a previous root gave %v", err)
	}
	if got, before, err := Pair(digestOf, live, nil, nil); err != nil || len(got) == 0 || before != nil {
		t.Fatalf("a live root alone gave %v", err)
	}
	if _, _, err := Pair(digestOf, nil, nil, nil); !errors.Is(err, memoryrules.ErrEmptyKey) {
		t.Fatalf("an empty live root gave %v", err)
	}
	if _, err := Labelled(digestOf, [][]byte{live, nil}); !errors.Is(err, memoryrules.ErrEmptyKey) {
		t.Fatalf("an empty root in the list gave %v", err)
	}
}

func TestTheInputKeyFileIsMadeOnceThenReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage", InputKeyFile)
	made, err := FileKey(path)
	if err != nil || len(made) != 32 {
		t.Fatalf("got %d bytes, %v", len(made), err)
	}
	read, err := FileKey(path)
	if err != nil || !bytes.Equal(read, made) {
		t.Fatalf("the kept key read back as another: %v", err)
	}
	if err := os.WriteFile(path, []byte("not hex"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FileKey(path); err == nil || !strings.Contains(err.Error(), "64 hex digits") {
		t.Fatalf("a key file that is not hex gave %v", err)
	}
}

func TestAnInputKeyFileThatCannotBeReadOrKeptIsRefused(t *testing.T) {
	dir := t.TempDir()
	if _, err := FileKey(dir); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("a folder read as a key file gave %v", err)
	}
	shut := filepath.Join(dir, "shut")
	if err := os.Mkdir(shut, 0o500); err != nil {
		t.Fatal(err)
	}
	if _, err := FileKey(filepath.Join(shut, InputKeyFile)); err == nil ||
		!strings.Contains(err.Error(), "cannot be kept") {
		t.Fatalf("a key file in a folder that cannot be written gave %v", err)
	}
	if _, err := FileKey(filepath.Join(shut, "sub", InputKeyFile)); err == nil ||
		!strings.Contains(err.Error(), "cannot be kept") {
		t.Fatalf("a key file in a folder that cannot be made gave %v", err)
	}
}
