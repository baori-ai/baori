//go:build !unix

package settings

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// staleLock is how old a lock file must be before a guard takes it as left by a guard that stopped while holding it.
const staleLock = time.Minute

// lockDaily takes the exclusive lock every guard process sharing the folder takes before it reads and writes the day's
// counts, so two guards never both count the last run of a day. It waits at most lockWait. Where flock is not
// available the lock is DailyLockFile created with O_EXCL and removed on release; one older than staleLock was left by
// a guard that stopped, and is taken over.
func lockDaily(dir string) (func(), error) {
	path := lockPath(dir)
	deadline := time.Now().Add(lockWait)
	for {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = file.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("the day's run count cannot be locked: %w", err)
		}
		if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > staleLock {
			_ = os.Remove(path)
			continue
		}
		if time.Now().After(deadline) {
			return nil, errLockBusy
		}
		time.Sleep(lockPoll)
	}
}
