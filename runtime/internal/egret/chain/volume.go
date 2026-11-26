package chain

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// lockMode is the mode of a lock file: the connector's user alone reads and writes it.
const lockMode = 0o600

// Lock takes the exclusive lock of a lock file on the state volume, creating the file, and gives the function that
// lets it go. Every process that writes the same store takes the same file, so the server and a local command such
// as break glass never write at once. The lock is not re-entrant: a holder must not take it again.
func Lock(path string) (func() error, error) {
	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR|os.O_CREATE, lockMode)
	if err != nil {
		return nil, fmt.Errorf("opening the lock file %s; give the connector's user write access to it: %w",
			filepath.Base(path), err)
	}
	if err := lockFile(file); err != nil {
		return nil, errors.Join(fmt.Errorf("locking %s: %w", filepath.Base(path), err), file.Close())
	}
	return file.Close, nil
}

// WriteOnce creates a file on the state volume that must not exist yet, with the connector's user alone able to read
// it. The bytes go to a temporary file that is synced first and then linked under its name, which fails with an error
// wrapping fs.ErrExist when the name exists, and the folder is synced after, so a crash or a full disk never leaves a
// file with part of its bytes.
func WriteOnce(path string, data []byte) error {
	name := filepath.Base(path)
	temp, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, written := temp.Write(data)
	if err := errors.Join(written, temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err := os.Link(temp.Name(), filepath.Clean(path)); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	return syncFolder(filepath.Dir(path))
}

// syncFolder syncs a folder, so a name linked into it survives a crash.
func syncFolder(dir string) error {
	folder, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return fmt.Errorf("syncing the folder %s: %w", filepath.Base(dir), err)
	}
	if err := errors.Join(folder.Sync(), folder.Close()); err != nil {
		return fmt.Errorf("syncing the folder %s: %w", filepath.Base(dir), err)
	}
	return nil
}
