package spend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// shared is what a book on a file holds so that other processes may write the same file: the path, the lock file
// beside it, how many bytes of the record this book has counted, and how a line is written.
type shared struct {
	path   string
	lock   *os.File
	offset int64
	logger *slog.Logger
	write  func(file *os.File, line []byte) error
}

func writeSynced(file *os.File, line []byte) error {
	_, err := file.Write(line)
	if err == nil {
		err = file.Sync()
	}
	return err
}

// openLock opens the lock file of a spend record and takes it.
func openLock(path string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Clean(path+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err == nil {
		err = lockFile(file)
		if err != nil {
			_ = file.Close()
		}
	}
	if err != nil {
		return nil, fmt.Errorf("locking the spend record: %w", err)
	}
	return file, nil
}

// hold takes the record's lock across processes and counts what other processes appended since this book last read,
// so a decision sees every guard's spend. It gives what lets the lock go.
func (b *Book) hold() (func(), error) {
	if b.file == nil {
		return func() {}, nil
	}
	if err := lockFile(b.shared.lock); err != nil {
		return nil, fmt.Errorf("locking the spend record: %w", err)
	}
	release := func() { _ = unlockFile(b.shared.lock) }
	if err := b.catchUp(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// catchUp reopens a record another guard replaced, then counts every whole line past the held offset. A torn last
// line, left by a guard that stopped mid-write, is cut; a broken line before it leaves the record unreadable.
func (b *Book) catchUp() error {
	if err := b.reopenReplaced(); err != nil {
		return err
	}
	info, err := b.file.Stat()
	if err != nil || info.Size() <= b.shared.offset {
		return err
	}
	data := make([]byte, info.Size()-b.shared.offset)
	if _, err := b.file.ReadAt(data, b.shared.offset); err != nil {
		return fmt.Errorf("reading the spend record: %w", err)
	}
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		var e store.SpendEntry
		if end < 0 || json.Unmarshal(data[:end], &e) != nil {
			return b.cutTorn(end == len(data)-1 || end < 0)
		}
		if e.Format != store.SpendFormat {
			b.broken = fmt.Errorf("%w: %s holds format %d, and this guard reads format %d", store.ErrSpendUnreadable,
				b.shared.path, e.Format, store.SpendFormat)
			return b.broken
		}
		b.count(e)
		b.shared.offset += int64(end) + 1
		data = data[end+1:]
	}
	return nil
}

func (b *Book) cutTorn(last bool) error {
	if !last {
		b.broken = fmt.Errorf("%w: %s has a broken line at byte %d", store.ErrSpendUnreadable, b.shared.path,
			b.shared.offset)
		return b.broken
	}
	b.shared.logger.Warn("the spend record's last line was torn, so it is skipped and cut",
		slog.String("path", b.shared.path), slog.Int64("offset", b.shared.offset))
	if err := b.file.Truncate(b.shared.offset); err != nil {
		return fmt.Errorf("cutting the spend record: %w", err)
	}
	return nil
}

// reopenReplaced opens the record again and counts it from the start when another guard pruned it into a new file.
func (b *Book) reopenReplaced() error {
	held, err := b.file.Stat()
	if err != nil {
		return fmt.Errorf("reading the spend record: %w", err)
	}
	now, err := os.Stat(b.shared.path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && os.SameFile(held, now)) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading the spend record: %w", err)
	}
	file, err := os.OpenFile(filepath.Clean(b.shared.path), os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("opening the spend record: %w", err)
	}
	_ = b.file.Close()
	b.file, b.index, b.shared.offset = file, map[string]*month{}, 0
	return nil
}

// appendLine writes one line at the end of the record and syncs it. A write that fails part way is cut back to the
// last good line, so the record stays readable.
func (b *Book) appendLine(line []byte) error {
	if err := b.shared.write(b.file, line); err != nil {
		return errors.Join(err, b.file.Truncate(b.shared.offset))
	}
	b.shared.offset += int64(len(line))
	return nil
}
