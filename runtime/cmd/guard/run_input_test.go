package main

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/internal/memorykeys"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

type sealedBy struct{ sealer sqlstore.InputSealer }

func (s *sealedBy) SealInputs(sealer sqlstore.InputSealer) { s.sealer = sealer }

func storeIn(t *testing.T) serving {
	t.Helper()
	return serving{options: serveOptions{Store: filepath.Join(t.TempDir(), ".baori", "baori.db")}, env: envWith("")}
}

func TestAC8TheRunInputKeyIsMadeOnceBesideTheStoreAndKeptOwnerOnly(t *testing.T) {
	s := storeIn(t)
	first, err := inputRoot(s)
	if err != nil || len(first) != 32 {
		t.Fatalf("got %d bytes, %v", len(first), err)
	}
	path := filepath.Join(filepath.Dir(s.options.Store), memorykeys.InputKeyFile)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the key file is %v (%v)", info, err)
	}
	again, err := inputRoot(s)
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("a restarted guard reads another key (%v)", err)
	}
}

func TestAC8TheRunInputKeyComesFromBAORIMEMORYKEYWhenItIsSet(t *testing.T) {
	root := bytes.Repeat([]byte{7}, 32)
	s := storeIn(t)
	s.options.Mode = engine.ModeLive
	s.env = envWith(hex.EncodeToString(root))
	got, err := inputRoot(s)
	if err != nil || !bytes.Equal(got, root) {
		t.Fatalf("got %x, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.options.Store), memorykeys.InputKeyFile)); err == nil {
		t.Fatal("a key file was made while BAORI_MEMORY_KEY is set")
	}
	s.env = envWith("short")
	if _, err := sealInputs(s, &sealedBy{}); err == nil || strings.Contains(err.Error(), "short") {
		t.Fatalf("a bad BAORI_MEMORY_KEY gave %v", err)
	}
}

func TestAC8FakesModeSealsRunInputsUnderTheKeyFileAndNeverLoadsTheMemoryKey(t *testing.T) {
	s := storeIn(t)
	s.env = envWith("canary-memory-key")
	got, err := inputRoot(s)
	if err != nil || len(got) != 32 {
		t.Fatalf("got %d bytes, %v", len(got), err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.options.Store), memorykeys.InputKeyFile)); err != nil {
		t.Fatalf("fakes mode made no key file: %v", err)
	}
}

func TestAC8ABrokenRunInputKeyFileIsRefusedWithASentence(t *testing.T) {
	s := storeIn(t)
	path := filepath.Join(filepath.Dir(s.options.Store), memorykeys.InputKeyFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sealInputs(s, &sealedBy{}); err == nil || !strings.Contains(err.Error(), "restore it") {
		t.Fatalf("got %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := inputRoot(s); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("got %v", err)
	}
}

func TestAC8TheRunInputKeyCannotBeKeptWhereALinkPointsNowhere(t *testing.T) {
	root := t.TempDir()
	nowhere := filepath.Join(root, "gone", "gone")
	if err := os.Symlink(nowhere, filepath.Join(root, "folder")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(nowhere, filepath.Join(root, memorykeys.InputKeyFile)); err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{filepath.Join(root, "folder", "baori.db"), filepath.Join(root, "baori.db")} {
		s := serving{options: serveOptions{Store: at}}
		if _, err := inputRoot(s); err == nil || !strings.Contains(err.Error(), "cannot be kept") {
			t.Fatalf("%s: got %v", at, err)
		}
	}
}

func TestAC8TheGuardSealsTheRunInputsOfItsEmbeddedStore(t *testing.T) {
	s := storeIn(t)
	s.options.StoreConfig = filepath.Join(t.TempDir(), "none.json")
	opened, err := openStore(t.Context(), s, nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	input := map[string]any{"customerId": "C-GUARD-CANARY"}
	if err := opened.CreateRun(store.Run{ID: "r1", Status: store.RunRunning, Input: input}); err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = opened.Close()
	data, _ := os.ReadFile(s.options.Store)
	if bytes.Contains(data, []byte("C-GUARD-CANARY")) {
		t.Fatal("the run input is in the store file in clear")
	}
	again, err := openStore(t.Context(), s, nil)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = again.Close() }()
	run, _, err := again.LoadRun("r1")
	if err != nil || !reflect.DeepEqual(run.Input, input) {
		t.Fatalf("got %v (%v)", run.Input, err)
	}
}

func TestAC8AStoreWhoseRunInputKeyIsBrokenDoesNotOpen(t *testing.T) {
	s := storeIn(t)
	path := filepath.Join(filepath.Dir(s.options.Store), memorykeys.InputKeyFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.options.StoreConfig = filepath.Join(t.TempDir(), "none.json")
	if _, err := openStore(t.Context(), s, nil); err == nil || !strings.Contains(err.Error(), "restore it") {
		t.Fatalf("a store whose input key is broken opened: %v", err)
	}
}
