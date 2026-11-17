//go:build unix

package spend

import (
	"os"
	"syscall"
)

// lockFile waits for the spend record's lock, which every guard on the same file takes before it reads or writes.
func lockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
}

// unlockFile lets the lock go.
func unlockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}

// tryLockFile takes the lock only when no one holds it, and tells whether it did.
func tryLockFile(file *os.File) bool {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}
