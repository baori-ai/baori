//go:build unix

package settings

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// lockDaily takes the exclusive lock every guard process sharing the folder takes before it reads and writes the day's
// counts, so two guards never both count the last run of a day. It waits at most lockWait. The lock is an flock on
// DailyLockFile, which the system lets go of when a process ends, so a guard that stops never leaves the folder
// locked.
func lockDaily(dir string) (func(), error) {
	file, err := os.OpenFile(lockPath(dir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("the day's run count lock cannot be opened: %w", err)
	}
	deadline := time.Now().Add(lockWait)
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = file.Close()
			return nil, fmt.Errorf("the day's run count cannot be locked: %w", err)
		}
		if time.Now().After(deadline) {
			_ = file.Close()
			return nil, errLockBusy
		}
		time.Sleep(lockPoll)
	}
}
