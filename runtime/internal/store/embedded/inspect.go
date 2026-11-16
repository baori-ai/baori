package embedded

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

// Health is what doctor shows of the store file: its schema version against this guard's, and why it is not healthy.
type Health struct {
	Version int    `json:"version"`
	Current int    `json:"current"`
	OK      bool   `json:"ok"`
	Reason  string `json:"reason,omitempty"`
}

// Inspect reads the store file's schema version without writing to it or taking its lock, so doctor can look while a
// guard runs on it, and says whether the file is writable and at a version this guard starts on.
func Inspect(ctx context.Context, path string) Health {
	health := Health{Current: len(steps())}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		health.OK, health.Reason = true, "not created yet; the guard creates it on first start"
		return health
	}
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY, fileMode)
	if err != nil {
		health.Reason = fmt.Sprintf("the file is not writable: %v", err)
		return health
	}
	_ = file.Close()
	found, err := readVersion(ctx, sqliteDriver, path)
	if err != nil {
		health.Reason = unreadable(path, err).Error()
		return health
	}
	health.Version = found
	if _, err := schema.Decide(path, found, health.Current); err != nil {
		health.Reason = err.Error()
		return health
	}
	health.OK = true
	return health
}

// readVersion reads the schema version on one connection that waits on the busy timeout while another process holds
// the file (RL-c595, RL-a7f8).
func readVersion(ctx context.Context, driver, path string) (int, error) {
	db, err := sql.Open(driver, "file:"+path+"?mode=ro"+busyTimeout)
	if err != nil {
		return 0, fmt.Errorf("opening %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()
	found := 0
	err = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM baori_schema`).Scan(&found)
	return found, err
}
