package sqlstore_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const inputCanary = "C-INPUT-CANARY-8812"

func sealerOf(t *testing.T, root byte) *memory.Sealer {
	t.Helper()
	key := bytes.Repeat([]byte{root}, 32)
	sealer, err := memory.NewSealer(memorytest.Derive(t, key).Input, rand.Reader)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}
	return sealer
}

func sealedAt(t *testing.T, path string, sealer sqlstore.InputSealer) *embedded.Store {
	t.Helper()
	s, err := embedded.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if sealer != nil {
		s.SealInputs(sealer)
	}
	return s
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	matches, _ := filepath.Glob(path + "*")
	var all []byte
	for _, name := range matches {
		data, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}
		all = append(all, data...)
	}
	return all
}

func inputRun() store.Run {
	return store.Run{ID: "r1", Status: store.RunRunning, Input: map[string]any{"customerId": inputCanary}}
}

func TestAC8ASealedStorePassesTheStoreSuite(t *testing.T) {
	conformance.Store(t, conformance.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		return sealedAt(t, filepath.Join(t.TempDir(), "baori.db"), sealerOf(t, 1))
	}})
}

func TestAC8ARunInputIsSealedAtRestAndOpensOnRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	s := sealedAt(t, path, sealerOf(t, 1))
	if err := s.CreateRun(inputRun()); err != nil {
		t.Fatalf("create: %v", err)
	}
	run := inputRun()
	run.Status = store.RunWaiting
	if err := s.UpdateRun(run); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if bytes.Contains(fileBytes(t, path), []byte(inputCanary)) {
		t.Fatalf("the run input is in the store file in clear")
	}
	again := sealedAt(t, path, sealerOf(t, 1))
	defer func() { _ = again.Close() }()
	read, _, err := again.LoadRun("r1")
	if err != nil || !reflect.DeepEqual(read.Input, inputRun().Input) {
		t.Fatalf("the input read back is %v (%v)", read.Input, err)
	}
	listed, err := again.Runs(store.RunWaiting)
	if err != nil || len(listed) != 1 || !reflect.DeepEqual(listed[0].Input, inputRun().Input) {
		t.Fatalf("the input listed is %v (%v)", listed, err)
	}
}

func TestAC8ASealedInputDoesNotOpenWithoutItsKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	s := sealedAt(t, path, sealerOf(t, 1))
	if err := s.CreateRun(inputRun()); err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = s.Close()
	for name, sealer := range map[string]sqlstore.InputSealer{"no key": nil, "another key": sealerOf(t, 2)} {
		other := sealedAt(t, path, sealer)
		_, _, err := other.LoadRun("r1")
		_ = other.Close()
		if !errors.Is(err, sqlstore.ErrSealedInput) || bytes.Contains([]byte(err.Error()), []byte(inputCanary)) {
			t.Fatalf("%s: reading gave %v", name, err)
		}
	}
}

func TestAC8ARunWrittenBeforeSealingIsReadAndSealedAtItsNextWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	before := sealedAt(t, path, nil)
	if err := before.CreateRun(inputRun()); err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = before.Close()
	s := sealedAt(t, path, sealerOf(t, 1))
	read, _, err := s.LoadRun("r1")
	if err != nil || !reflect.DeepEqual(read.Input, inputRun().Input) {
		t.Fatalf("the old input read back is %v (%v)", read.Input, err)
	}
	if err := s.UpdateRun(read); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if bytes.Contains(fileBytes(t, path), []byte(inputCanary)) {
		t.Fatalf("the old input is still in clear after its next write")
	}
}

func TestAC8EraseRemovesTheSealedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	s := sealedAt(t, path, sealerOf(t, 1))
	defer func() { _ = s.Close() }()
	if err := s.CreateRun(inputRun()); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.EraseContent("r1"); err != nil {
		t.Fatalf("erase: %v", err)
	}
	if bytes.Contains(fileBytes(t, path), []byte("sealedInput")) {
		t.Fatalf("the sealed input is still in the store after erase")
	}
	read, _, err := s.LoadRun("r1")
	if err != nil || read.Input != nil {
		t.Fatalf("an erased run reads %v (%v)", read.Input, err)
	}
}
