package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// @obligation AC-24
func TestAC24APassingEntriesReadErrorIsGivenBackSoTheDeliverWakeIsRetried(t *testing.T) {
	passing := errors.New("the disk did not answer")
	table, err := loaded(func() (*entries.Table, error) { return nil, passing })()
	if !errors.Is(err, passing) || table != nil {
		t.Errorf("a passing read gave %v, %v; want the error back and no table", table, err)
	}
	missing := filepath.Join(t.TempDir(), "entries.json")
	table, err = loaded(entries.NewSource(missing).Read)()
	if err != nil || table == nil || len(table.Deliveries) != 0 {
		t.Errorf("a missing entries file gave %v, %v; want the empty table", table, err)
	}
	unreadable := t.TempDir()
	table, err = loaded(entries.NewSource(unreadable).Read)()
	if err == nil || errors.Is(err, fs.ErrNotExist) || table != nil {
		t.Errorf("an entries path that cannot be read gave %v, %v; want the read error", table, err)
	}
	wrapped := fmt.Errorf("reading: %w", os.ErrNotExist)
	if _, err := loaded(func() (*entries.Table, error) { return nil, wrapped })(); err != nil {
		t.Errorf("a wrapped not-exist error gave %v, want the empty table", err)
	}
}
