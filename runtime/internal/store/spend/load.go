package spend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// flushed writes one entry as a line and syncs it to disk.
func flushed(file *os.File, e store.SpendEntry) error {
	line, err := json.Marshal(e)
	if err == nil {
		_, err = file.Write(append(line, '\n'))
	}
	if err == nil {
		err = file.Sync()
	}
	return err
}

// read gives every whole entry and the length of the whole lines, or -1 when nothing was torn. Only the last line can
// be torn by a crash; a broken line before it leaves the record unreadable.
func read(path string, logger *slog.Logger) ([]store.SpendEntry, int64, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, -1, nil
	}
	if err != nil {
		return nil, -1, fmt.Errorf("reading the spend record: %w", err)
	}
	entries := []store.SpendEntry{}
	var offset int64
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		var e store.SpendEntry
		if end < 0 || json.Unmarshal(data[:end], &e) != nil {
			if end < 0 || end == len(data)-1 {
				logger.Warn("the spend record's last line was torn, so it is skipped and cut",
					slog.String("path", path), slog.Int64("offset", offset))
				return entries, offset, nil
			}
			return nil, -1, fmt.Errorf("%w: %s has a broken line at byte %d", store.ErrSpendUnreadable, path, offset)
		}
		entries = append(entries, e)
		offset += int64(end) + 1
		data = data[end+1:]
	}
	return entries, -1, nil
}

func pruned(entries []store.SpendEntry, now time.Time) []store.SpendEntry {
	oldest := store.MonthOf(time.Date(now.UTC().Year(), now.UTC().Month()-keptMonths+1, 1, 0, 0, 0, 0, time.UTC))
	kept := make([]store.SpendEntry, 0, len(entries))
	for _, e := range entries {
		if e.Month >= oldest {
			kept = append(kept, e)
		}
	}
	return kept
}

// rewrite replaces the record with the kept entries through a temporary file and a rename.
func rewrite(path string, kept []store.SpendEntry) error {
	temp := path + ".tmp"
	file, err := os.OpenFile(filepath.Clean(temp), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	for _, e := range kept {
		if err == nil {
			err = flushed(file, e)
		}
	}
	if file != nil {
		err = errors.Join(err, file.Close())
	}
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		return fmt.Errorf("pruning the spend record: %w", err)
	}
	return nil
}
