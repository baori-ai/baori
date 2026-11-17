package spend

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// owner is the file a book holds locked for as long as it is open, so another guard on the same record can tell its
// reservations are still live.
type owner struct {
	id   string
	file *os.File
}

func ownersDir(path string) string {
	return path + ".owners"
}

// claimOwner names this book and locks its owner file until the book closes.
func claimOwner(path string) (owner, error) {
	raw := make([]byte, 12)
	_, _ = rand.Read(raw)
	id := hex.EncodeToString(raw)
	dir := ownersDir(path)
	err := os.MkdirAll(filepath.Clean(dir), 0o700)
	var file *os.File
	if err == nil {
		file, err = os.OpenFile(filepath.Clean(filepath.Join(dir, id)), os.O_CREATE|os.O_RDWR, 0o600)
	}
	if err != nil {
		return owner{}, fmt.Errorf("naming this guard on the spend record: %w", err)
	}
	return owner{id: id, file: file}, lockFile(file)
}

// release lets the owner file go and removes it.
func (o owner) release(path string) error {
	return errors.Join(unlockFile(o.file), o.file.Close(), removeOwner(path, o.id))
}

func removeOwner(path, id string) error {
	err := os.Remove(filepath.Join(ownersDir(path), id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ownerGone tells whether the book that took a reservation is no longer open: it named no owner, its owner file is
// missing, or its owner file can be locked because no open book holds it.
func ownerGone(path, id string) bool {
	if id == "" || filepath.Base(id) != id {
		return true
	}
	file, err := os.OpenFile(filepath.Clean(filepath.Join(ownersDir(path), id)), os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	defer func() { _ = file.Close() }()
	if !tryLockFile(file) {
		return false
	}
	_ = unlockFile(file)
	_ = removeOwner(path, id)
	return true
}
