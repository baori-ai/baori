//go:build unix

package chain

import (
	"os"
	"syscall"
)

// lockFile waits for the exclusive lock of an open lock file, which every process on the same state volume takes.
func lockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
}
